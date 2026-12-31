package pages

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
	"github.com/sourcehaven-bv/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// Input name prefixes of a form: a property, a single relation or the kept
// targets of a many relation, an added target of a many relation, a file.
const (
	inProp    = "p:"
	inRel     = "r:"
	inRelAdd  = "r+:"
	inFile    = "f:"
	inContent = "content"
)

// formBlock is the subject block of a form page.
const formBlock = "form"

// relTarget is one target of a relation: its type and id.
type relTarget struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Direction string `json:"direction,omitempty"`
}

// relValue encodes a target as an input value: "type:id".
func relValue(t relTarget) string { return t.Type + ":" + t.ID }

// parseRelValue decodes an input value of a relation input.
func parseRelValue(v string) (relTarget, bool) {
	typ, id, ok := strings.Cut(v, ":")
	if !ok || typ == "" || id == "" || strings.ContainsAny(v, "/\x00") {
		return relTarget{}, false
	}
	return relTarget{Type: typ, ID: id}, true
}

// formCtx is one build of a form page.
type formCtx struct {
	conditions draftRules
	in         Input
	schema     *v1.Schema
	d          formDef
	def        v1.EntityType
	// addr is the entity an edit form edits.
	addr string
	e    *v1.Entity
	// current maps a relation wire key to the targets the entity has.
	current map[string][]relTarget
	titles  map[string]string
	// prefill are the starting values of a create form, by input name.
	prefill map[string]any
	// inputs of the step's save action; rels and files say what they write.
	inputs []formInput
	props  map[string]fieldRef
	rels   map[string]formRelation
	files  map[string]bool
	// fixed are the hidden fields' values, set on create.
	fixed map[string]any
	// linked are the targets a create form starts with, by [linkKey]: the
	// entity a contextual create links to, or the relations a duplicate
	// keeps.
	linked map[string][]relTarget
	// templates are the body templates of the type of a create form.
	templates []template
	// creates maps each type the user may create from a relation input to
	// its create form, as rela's sidebar offers it (inline_create).
	creates map[string]string
}

// accepted holds the values of a create the user was warned about, bound
// to the principal: the same values sent again save despite the warnings.
var accepted tokenStore[string]

// buildForm builds the form pages form/{id}, form/{id}/{entity},
// new/{type} and edit/{type}/{entity}. Actions open them as tasks.
func buildForm(ctx context.Context, in Input) (Built, error) {
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	var d formDef
	addr := in.Args["entity"]
	switch {
	case in.Args["id"] != "":
		var ok bool
		if d, ok = configForm(in.Config, in.Args["id"]); !ok {
			return Built{}, server.ErrNotFound
		}
		if addr != "" {
			// A create form reused for an existing record needs an edit title.
			// Keep the author's own title on dedicated edit forms.
			if !d.edit {
				d.title = Tf(in.Lang, "Edit %s", labelOfType(schema, d.typ))
			}
			d.edit = true
		} else if d.edit {
			return Built{}, server.ErrNotFound
		}
	default:
		if _, ok := schema.Entities[in.Args["type"]]; !ok {
			return Built{}, server.ErrNotFound
		}
		d = generatedForm(in.Lang, schema, in.Args["type"], addr != "")
		d.body = bodyEnabled(in.Config, d.typ)
	}
	return buildFormDef(ctx, in, schema, d, addr, nil)
}

// buildFormDef builds form d; addr names the edited entity, prefill holds
// extra starting values of a create form (quick entry).
func buildFormDef(ctx context.Context, in Input, schema *v1.Schema, d formDef, addr string,
	prefill map[string]any) (Built, error) {
	def, ok := schema.Entities[d.typ]
	if !ok || def.Plural == "" || len(d.steps) == 0 {
		return Built{}, server.ErrNotFound
	}
	fc := &formCtx{in: in, schema: schema, d: d, def: def, addr: addr, prefill: map[string]any{},
		props: map[string]fieldRef{}, rels: map[string]formRelation{}, files: map[string]bool{},
		fixed: map[string]any{}, titles: map[string]string{}, linked: map[string][]relTarget{}}
	if d.edit {
		if err := fc.loadEdited(ctx); err != nil {
			return Built{}, err
		}
	} else if err := fc.loadPrefill(ctx, prefill); err != nil {
		return Built{}, err
	}
	if sb, err := getJSON[v1.SidebarResponse](ctx, fc.in.API, sidebarPath(fc.in.Target.Space)); err == nil {
		fc.creates = sb.InlineCreate
	}
	fc.buildInputs()
	fc.prepareConditions()
	return Built{Page: fc.page(ctx), Submit: fc.submit}, nil
}

func (fc *formCtx) loadEdited(ctx context.Context) error {
	e, err := readEntity(ctx, fc.in.API, fc.def.Plural, fc.addr, source.Read{})
	if err != nil {
		return ReadError(err)
	}
	fc.e = e
	// A write names one face: the one read, when the path names none.
	if !strings.Contains(fc.addr, "@") {
		fc.addr = createdAddr(e)
	}
	fc.current = map[string][]relTarget{}
	if fc.hasRelations() {
		var rels map[string][]relTarget
		path := entityAPIPath(fc.def.Plural, fc.addr) + "/relations"
		if err := fc.in.API.Do(ctx, http.MethodGet, path, nil, &rels); err != nil {
			return ReadError(err)
		}
		fc.current = rels
		var names []string
		for _, st := range fc.d.steps {
			for _, r := range st.relations {
				names = append(names, fc.wireKey(r))
			}
		}
		q := url.Values{"include": {strings.Join(names, ",")}}
		var withIncl v1.Entity
		if err := fc.in.API.Do(ctx, http.MethodGet, source.PathWith(entityAPIPath(fc.def.Plural, fc.addr), q),
			nil, &withIncl); err == nil {
			for id, inc := range withIncl.Included {
				fc.titles[id] = inc.Title
			}
		}
		for _, ts := range rels {
			for _, t := range ts {
				fc.readTitle(ctx, t)
			}
		}
	}
	return nil
}

func (fc *formCtx) hasRelations() bool {
	return slices.ContainsFunc(fc.d.steps, func(s formStep) bool { return len(s.relations) > 0 })
}

// loadPrefill reads the starting values of a create form, each over the
// one before: a template (`template`, else the type's default template, as
// the SPA applies it), the source of a duplicate (`copy`), the `set_` keys,
// extra, and the values "Create and add another" kept (`keep`).
func (fc *formCtx) loadPrefill(ctx context.Context, extra map[string]any) error {
	q := fc.in.Target.Query
	links := q[relPrefillKey]
	fc.templates = readTemplates(ctx, fc.in.API, fc.d.typ)
	if t, ok := fc.chosenTemplate(); ok {
		for k, v := range t.Properties {
			fc.prefill[inProp+k] = v
		}
		if t.Content != "" {
			fc.prefill[inContent] = t.Content
		}
	}
	if src := q.Get("copy"); src != "" {
		e, err := readEntity(ctx, fc.in.API, fc.def.Plural, src, source.Read{})
		if err != nil {
			return ReadError(err)
		}
		for k, v := range e.Properties {
			// A new record owns its own files and external references and
			// enters its state machine at the initial state.
			switch fc.def.Properties[k].Type {
			case "file", "external_ref":
				continue
			}
			if e.Transitions != nil {
				if _, machine := (*e.Transitions)[k]; machine {
					continue
				}
			}
			if fc.in.Config != nil && !fc.in.Config.EntityViews[fc.d.typ].Duplicate.CarriesProperty(k) {
				continue
			}
			fc.prefill[inProp+k] = v
		}
		fc.prefill[inContent] = e.Content
		// A duplicate starts with every relation of its source (C-11); the
		// user drops the ones the copy should not keep.
		links = append(links, fc.copyLinks(ctx, src)...)
	}
	fc.loadLinked(ctx, links)
	// A create from a relation input (core 6.5.2) passes the search text
	// as q: it prefills the primary property.
	if s := strings.TrimSpace(q.Get("q")); s != "" && fc.e == nil && fc.def.Primary != "" {
		fc.prefill[inProp+fc.def.Primary] = s
	}
	// `set_<property>` keys preset a property of the type, as a board's
	// lane create sets the lane's value.
	for k, v := range q {
		if prop, ok := strings.CutPrefix(k, formSetPrefix); ok && len(v) > 0 {
			if _, known := fc.def.Properties[prop]; known {
				fc.prefill[inProp+prop] = v[0]
			}
		}
	}
	maps.Copy(fc.prefill, extra)
	if id := q.Get(keepKey); id != "" {
		kept, _ := keptValues.get(principalOf(ctx), id)
		maps.Copy(fc.prefill, kept)
	}
	return nil
}

// chosenTemplate is the template the create form starts from: the one the
// query names, else the default one. ok is false when the type has none
// or the query names an unknown one.
func (fc *formCtx) chosenTemplate() (template, bool) {
	q := fc.in.Target.Query
	if q.Has("template") {
		i := slices.IndexFunc(fc.templates, func(t template) bool { return t.Name == q.Get("template") })
		if i < 0 {
			return template{}, false
		}
		return fc.templates[i], true
	}
	return defaultTemplate(fc.templates)
}

// defaultTemplate is the template a create form uses unless one is chosen:
// the unnamed one (`<type>.md`), else the first.
func defaultTemplate(ts []template) (template, bool) {
	if len(ts) == 0 {
		return template{}, false
	}
	if i := slices.IndexFunc(ts, func(t template) bool { return t.Name == "" }); i >= 0 {
		return ts[i], true
	}
	return ts[0], true
}

// copyLinks are the relations of entity src as linked starting targets.
// A failed read keeps none.
func (fc *formCtx) copyLinks(ctx context.Context, src string) []string {
	var rels map[string][]relTarget
	if err := fc.in.API.Do(ctx, http.MethodGet, entityAPIPath(fc.def.Plural, src)+"/relations", nil, &rels); err != nil {
		return nil
	}
	var out []string
	for _, key := range slices.Sorted(maps.Keys(rels)) {
		rel := relationOfKey(fc.schema, key)
		if rel == "" {
			continue
		}
		for _, t := range rels[key] {
			if t.ID == strings.SplitN(src, "@", 2)[0] {
				continue
			}
			out = append(out, relPrefill(fc.schema, rel, t.Direction == "incoming", t.Type, t.ID))
		}
	}
	return out
}

// formSetPrefix starts a create form's query key that presets a property.
const formSetPrefix = "set_"

// wireKey is the key of relation r in an entity's relations: the relation
// name outgoing, its inverse name incoming.
func (fc *formCtx) wireKey(r formRelation) string {
	if r.direction == "incoming" {
		if rt, ok := fc.schema.Relations[r.relation]; ok && rt.Inverse != nil && rt.Inverse.ID != "" {
			return rt.Inverse.ID
		}
	}
	return r.relation
}

// targetTypes are the entity types relation r may point at.
func (fc *formCtx) targetTypes(r formRelation) []string {
	if r.targetType != "" {
		return []string{r.targetType}
	}
	rt := fc.schema.Relations[r.relation]
	if r.direction == "incoming" {
		return rt.From
	}
	return rt.To
}

// single reports whether relation r holds at most one target on this side.
func (fc *formCtx) single(r formRelation) bool {
	rt := fc.schema.Relations[r.relation]
	limit := rt.MaxOutgoing
	if r.direction == "incoming" {
		limit = rt.MaxIncoming
	}
	return limit != nil && *limit == 1
}

// startValue is the starting value of input name: the prefill, else def.
func (fc *formCtx) startValue(name string, def any) any {
	if v, ok := fc.prefill[name]; ok {
		return v
	}
	return def
}

// buildInputs makes the inputs of every step. The steps of a wizard are
// sections of the one form, headed by their titles.
func (fc *formCtx) buildInputs() {
	for i, st := range fc.d.steps {
		first := len(fc.inputs)
		fc.stepInputs(st)
		if len(fc.d.steps) > 1 {
			group := cmp.Or(st.title, Tf(fc.in, "Step %d", i+1))
			for j := first; j < len(fc.inputs); j++ {
				fc.inputs[j].Group = group
				fc.inputs[j].WizardStep = i + 1
			}
			if first < len(fc.inputs) {
				fc.inputs[first].GroupText = st.description
			}
		}
	}
	if fc.d.body {
		cur := any("")
		if fc.e != nil {
			cur = fc.e.Content
		}
		fc.inputs = append(fc.inputs, formInput{Name: inContent, Label: T(fc.in, "Description"), Type: "longtext",
			Format: formatMarkdown, Value: fc.startValue(inContent, cur), Suggest: mentionSuggest(fc.in.Target.Space)})
	}
}

// stepInputs makes the inputs of step st.
func (fc *formCtx) stepInputs(st formStep) {
	for _, f := range st.fields {
		prop, ok := fc.def.Properties[f.property]
		if !ok || fc.e != nil && viewRedacted(fc.e, f.property) {
			continue
		}
		name := inProp + f.property
		if f.hidden {
			if !fc.d.edit && f.def != "" {
				fc.fixed[f.property] = f.def
			}
			continue
		}
		var cur any
		if fc.e != nil {
			cur = fc.e.Properties[f.property]
		} else {
			cur = cmp.Or(f.def, prop.Default)
			if cur == "" {
				cur = nil
			}
		}
		cur = fc.startValue(name, cur)
		k := kindOf(fc.schema, prop, f.widget)
		if k == kindFile {
			fc.inputs = append(fc.inputs, formInput{Name: inFile + f.property,
				Label: cmp.Or(f.label, propLabel(prop, f.property)), Type: "file", Required: prop.Required && cur == nil, Span: f.span, Help: f.help})
			fc.files[f.property] = true
			continue
		}
		var tr []v1.Transition
		if f.transitions != nil && fc.e != nil {
			from := stringValue(cur)
			tr = []v1.Transition{}
			for _, to := range f.transitions[from] {
				tr = append(tr, v1.Transition{To: to, Allowed: true})
			}
		}
		if fc.e != nil && fc.e.Transitions != nil {
			if t, ok := (*fc.e.Transitions)[f.property]; ok {
				tr = t
			}
		}
		var opts map[string]bool
		if fc.e != nil && fc.e.FieldAffordances != nil {
			opts = (*fc.e.FieldAffordances)[f.property].Options
		}
		in, ok := fieldInput(fc.in.Lang, fc.schema, f.property, prop, f.widget, cur, tr, opts)
		if !ok {
			continue
		}
		in = withChoiceColors(in, newValuesIn(fc.schema, fc.in), fc.d.typ, f.property)
		if k == kindExternalRef {
			// Read only: shown with the system that sets it when it has a
			// value, never written (core 6.5: a readonly input is not sent).
			if in.Value == "" {
				continue
			}
			in.Name, in.Label = name, cmp.Or(f.label, in.Label)
			fc.inputs = append(fc.inputs, in)
			continue
		}
		if fc.e != nil && !writable(fc.e, f.property) {
			continue
		}
		in.Placeholder = f.placeholder
		in.Name, in.Help, in.Span = name, formGuidance(f.help, in.Help), f.span
		if f.label != "" {
			in.Label = f.label
		}
		if f.required != nil {
			in.Required = *f.required
		}
		fc.inputs = append(fc.inputs, in)
		fc.props[f.property] = fieldRef{prop: prop, kind: k}
	}
	for _, r := range st.relations {
		fc.relationInputs(r)
	}
}

// pickSource is the path of the picker page of types in space.
func pickSource(space string, types []string) string {
	esc := make([]string, len(types))
	for i, t := range types {
		esc[i] = url.PathEscape(t)
	}
	return inSpace(space, "/pick/"+strings.Join(esc, ","))
}

// relationInputs adds the inputs of relation r: one relation input for a
// single relation; for a many relation the kept targets as a multichoice
// (edit) and one relation input to add a target.
func (fc *formCtx) relationInputs(r formRelation) {
	types := fc.targetTypes(r)
	if len(types) == 0 {
		return
	}
	key := fc.wireKey(r)
	label := cmp.Or(r.label, fc.relationLabel(r))
	targets := fc.current[key]
	if fc.e == nil {
		targets = fc.linked[linkKey(r.relation, r.direction == "incoming")]
	}
	var current []choice
	for _, t := range targets {
		if r.direction == "incoming" && t.Direction == "outgoing" || r.direction != "incoming" && t.Direction == "incoming" {
			continue
		}
		if fc.e == nil && !slices.Contains(types, t.Type) {
			continue
		}
		current = append(current, choice{Value: relValue(t), Label: cmp.Or(fc.titles[t.ID], t.ID)})
	}
	fc.rels[key] = r
	help := r.help
	if len(current) == 0 {
		help = formGuidance(help, r.emptyMessage)
	}
	src := pickSource(fc.in.Target.Space, types)
	if fc.single(r) {
		in := formInput{Name: inRel + key, Label: label, Type: "relation", Source: src, Required: r.required,
			Help: help, Choices: current, Create: fc.createEntries(types)}
		if len(current) > 0 {
			in.Value = current[0].Value
		}
		in.Value = fc.startValue(in.Name, in.Value)
		fc.inputs = append(fc.inputs, in)
		return
	}
	if len(current) > 0 {
		vals := make([]string, len(current))
		for i, c := range current {
			vals[i] = c.Value
		}
		fc.inputs = append(fc.inputs, formInput{Name: inRel + key, Label: label, Type: "multichoice",
			Value: fc.startValue(inRel+key, vals), Choices: current})
	}
	addLabel := label
	if len(current) > 0 {
		addLabel = "+ " + label
	}
	fc.inputs = append(fc.inputs, formInput{Name: inRelAdd + key, Label: addLabel, Type: "relation",
		Source: src, Help: help, Required: r.required && len(current) == 0, Value: fc.startValue(inRelAdd+key, nil),
		Create: fc.createEntries(types)})
}

// createEntries are the create entries of a relation input over types
// (core 6.5.2): one per type rela lets the user create, to its create
// form, whose stored outcome names the new item.
func (fc *formCtx) createEntries(types []string) []baseline.Create {
	var out []baseline.Create
	for _, t := range types {
		id := fc.creates[t]
		if id == "" {
			continue
		}
		out = append(out, baseline.Create{Label: Tf(fc.in, "New %s", strings.ToLower(labelOfType(fc.schema, t))),
			To: inSpace(fc.in.Target.Space, EntryPath("form", id))})
	}
	return out
}

// page is the form's page: an introduction when the form has a
// description, then the form, named by the title, with the save action. An
// edit form carries the version tokens of what it edits, by input name, so
// a save over another user's change is refused as stale.
func (fc *formCtx) page(ctx context.Context) *halyard.Page {
	title := cmp.Or(fc.d.title, humanize(fc.d.typ))
	// A wizard's steps say their own descriptions (see [formBlocks]).
	text := fc.d.description
	if len(fc.d.steps) == 1 {
		text = cmp.Or(fc.d.steps[0].description, text)
	}
	p := entryPage(title, formBlock, "", text, nil)
	p.Subject = formBlock
	label := T(ctx, "Create")
	if fc.d.edit {
		label = T(ctx, "Save")
	}
	panel, panelMarkup := fc.panelBlocks(ctx)
	if n, ok := typeNotice(fc.def); ok {
		panel = append([]halyard.Block{n}, panel...)
	}
	if fc.e != nil && !fc.e.Actions["update"] {
		p.Blocks, p.Markup = append(p.Blocks, panel...), panelMarkup
		return p
	}
	if text == "" {
		// An introduction without text only repeats the title.
		p.Blocks, p.Subject = nil, ""
	}
	p.Blocks, p.Markup = append(p.Blocks, panel...), panelMarkup
	save := halyard.Action{ID: "save", Label: label, Weight: "main", Key: "Enter",
		Scope: halyard.Scope{Level: halyard.LevelPage}, Kind: halyard.KindSubmit}
	save.Props = halyard.Props{"halyard.saveBeforeLeave": true}
	if !fc.d.edit && len(fc.d.steps) <= 1 && len(fc.templates) < 2 && len(panel) == 0 && text == "" && !fc.in.Target.Query.Has("copy") {
		save.Props["sail.composer"] = inProp + fc.def.Primary
	}
	if len(fc.conditions.Rules) > 0 {
		save.Props["halyard-components.conditions"] = fc.conditions
	}
	v := fc.versions()
	for name := range v {
		save.Touches = append(save.Touches, name)
	}
	slices.Sort(save.Touches)
	p.Actions = append(p.Actions, namedForm(pageForm(save, v, fc.inputs...), title))
	if fc.addsAnother() {
		// A second action of the same form (core 6.5): it saves the same
		// values, then opens a fresh form.
		p.Actions = append(p.Actions, halyard.Action{ID: saveAnother, Label: T(ctx, "Create and add another"),
			Kind: halyard.KindSubmit, Form: formID("save"), Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: formID("save")}}})
	}
	if a, ok := fc.templateChoice(ctx); ok {
		p.Actions = append(p.Actions, a)
	}
	return p
}

// saveAnother is the id of the "Create and add another" action.
const saveAnother = "save_another"

// addsAnother reports whether the form offers "Create and add another", as
// the SPA's create form does. A duplicate does not: it opens the copy.
func (fc *formCtx) addsAnother() bool {
	another := fc.in.Sail.Form(fc.d.id).AddAnother
	return (another == nil || *another) && !fc.d.edit && !fc.d.renews && !fc.in.Target.Query.Has("copy")
}

// templateChoice is the query form that picks the template a create form
// starts from, as the SPA's template select: it reopens the form with the
// template and the context the query gave (links, presets), but not the
// values kept by "Create and add another". Offered when the type has more
// than one template.
func (fc *formCtx) templateChoice(ctx context.Context) (halyard.Action, bool) {
	q := fc.in.Target.Query
	style := fc.in.Sail.Form(fc.d.id)
	if (style.TemplateSelect != nil && !*style.TemplateSelect) || fc.d.edit || len(fc.templates) < 2 || q.Has("copy") {
		return halyard.Action{}, false
	}
	in := formInput{Name: "template", Label: orStr(style.TemplateLabel, T(ctx, "Template")), Type: "choice", Required: true}
	if t, ok := fc.chosenTemplate(); ok {
		in.Value = t.Name
	}
	for _, t := range fc.templates {
		label := humanize(strings.NewReplacer("-", " ", "_", " ").Replace(t.Name))
		if strings.TrimSpace(label) == "" {
			label = T(ctx, "Default")
		}
		in.Choices = append(in.Choices, choice{Value: t.Name, Label: label})
	}
	base := cloneQuery(q)
	base.Del("template")
	base.Del(keepKey)
	to := formPath(fc.in.Target)
	if len(base) > 0 {
		to += "?" + base.Encode()
	}
	return withForm(halyard.Action{Kind: halyard.KindOpen, ID: "template", Label: T(ctx, "Use template"),
		Scope: halyard.Scope{Level: halyard.LevelPage}, To: to, Intent: "replace"}, in), true
}

// versions are the version tokens of the edited entity by input name: a
// property's under its input, the body's under inContent. Nil for a create.
func (fc *formCtx) versions() map[string]string {
	if fc.e == nil || fc.e.Versions == nil {
		return nil
	}
	v := map[string]string{}
	for name := range fc.props {
		if t := fc.e.Versions.Properties[name]; t != "" {
			v[inProp+name] = t
		}
	}
	// Rela versions all links together. Bind that snapshot to each
	// rendered relation input, including a picker with no current links.
	if t := fc.e.Versions.Relations; t != "" {
		for _, in := range fc.inputs {
			if strings.HasPrefix(in.Name, inRel) || strings.HasPrefix(in.Name, inRelAdd) {
				v[in.Name] = t
			}
		}
	}
	if fc.d.body && fc.e.Versions.Content != "" {
		v[inContent] = fc.e.Versions.Content
	}
	if len(v) == 0 {
		return nil
	}
	return v
}

// template is one body template of a type.
type template struct {
	Name       string         `json:"name"`
	Properties map[string]any `json:"properties"`
	Content    string         `json:"content"`
}

func readTemplates(ctx context.Context, api API, typ string) []template {
	var out []template
	if err := api.Do(ctx, http.MethodGet, apiV1+"_templates/"+url.PathEscape(typ), nil, &out); err != nil {
		return nil
	}
	return out
}

// errRelationTarget is the one refusal of a relation target rela does not
// accept: missing, hidden and forbidden alike, so the form is no existence
// oracle.
const errRelationTarget = "Pick an item from the list."

func (fc *formCtx) submit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	if a.ID != "save" && (a.ID != saveAnother || !fc.addsAnother()) {
		return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
			Detail: T(ctx, "This action is not available.")}), nil
	}
	values := maps.Clone(s.Values)
	clear, refusal := fc.applyConditions(ctx, s.Subject, values)
	if refusal != nil {
		return refusal, nil
	}
	w, refusal := fc.collect(s.Subject, values)
	w.unset = append(w.unset, clear...)
	if refusal != nil {
		return refusal, nil
	}
	if refusal := checkUploads(ctx, s.Subject, w.files); refusal != nil {
		return refusal, nil
	}
	if fc.d.edit {
		return fc.saveEdit(ctx, s, w)
	}
	o, err := fc.saveCreate(ctx, s, w, values)
	if err == nil && o != nil && o.Outcome == halyard.Stored && a.ID == saveAnother {
		fc.another(ctx, o, values)
	}
	return o, err
}

func isEmptyValue(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(t) == ""
	case []any:
		return len(t) == 0
	}
	return false
}

// formWrite is what a form submit writes.
type formWrite struct {
	props     map[string]any
	unset     []string
	content   *string
	relations map[string]relationsUpdate
	files     map[string]string
	relInputs []string
}

// collect turns the submitted values of every step into a write.
func (fc *formCtx) collect(subject string, values map[string]any) (formWrite, *halyard.Outcome) {
	w := formWrite{props: map[string]any{}, relations: map[string]relationsUpdate{}, files: map[string]string{}}
	maps.Copy(w.props, fc.fixed)
	for _, st := range fc.d.steps {
		for _, f := range st.fields {
			prop, ok := fc.def.Properties[f.property]
			if !ok || f.hidden {
				continue
			}
			k := kindOf(fc.schema, prop, f.widget)
			if k == kindFile {
				if id, ok := values[inFile+f.property].(string); ok && id != "" {
					w.files[f.property] = id
				}
				continue
			}
			raw, sent := values[inProp+f.property]
			if !sent {
				continue
			}
			val, err := wireValue(k, prop, raw)
			switch {
			case errors.Is(err, errEmpty):
				if fc.d.edit {
					w.unset = append(w.unset, f.property)
				}
			case err != nil:
				return w, errBadValue(fc.in.Lang, subject, inProp+f.property, err)
			default:
				w.props[f.property] = val
			}
		}
		for _, r := range st.relations {
			if refusal := fc.collectRelation(subject, r, values, &w); refusal != nil {
				return w, refusal
			}
		}
	}
	if c, ok := values[inContent].(string); ok && fc.d.body {
		w.content = &c
	}
	return w, nil
}

func (fc *formCtx) collectRelation(subject string, r formRelation, values map[string]any, w *formWrite) *halyard.Outcome {
	key := fc.wireKey(r)
	types := fc.targetTypes(r)
	bad := func(name string) *halyard.Outcome {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/" + name, Subject: subject,
			Detail: T(fc.in, errRelationTarget)})
	}
	parse := func(name string, v any) (relTarget, bool, *halyard.Outcome) {
		s, _ := v.(string)
		if strings.TrimSpace(s) == "" {
			return relTarget{}, false, nil
		}
		t, ok := parseRelValue(s)
		if !ok || !slices.Contains(types, t.Type) {
			return relTarget{}, false, bad(name)
		}
		return t, true, nil
	}
	ident := func(t relTarget) v1.ResourceIdentifier { return v1.ResourceIdentifier{Type: t.Type, ID: t.ID} }
	if fc.single(r) {
		name := inRel + key
		if _, sent := values[name]; !sent {
			return nil
		}
		w.relInputs = append(w.relInputs, name)
		t, ok, refusal := parse(name, values[name])
		if refusal != nil {
			return refusal
		}
		data := []v1.ResourceIdentifier{}
		if ok {
			data = append(data, ident(t))
		}
		if !ok && fc.e == nil {
			return nil
		}
		w.relations[key] = relationsUpdate{Data: &data}
		return nil
	}
	var u relationsUpdate
	if fc.e == nil {
		if kept, sent := values[inRel+key].([]any); sent {
			w.relInputs = append(w.relInputs, inRel+key)
			for _, k := range kept {
				t, ok, refusal := parse(inRel+key, k)
				if refusal != nil {
					return refusal
				}
				if ok {
					u.Add = append(u.Add, ident(t))
				}
			}
		}
	} else {
		if kept, sent := values[inRel+key].([]any); sent {
			w.relInputs = append(w.relInputs, inRel+key)
			keep := map[string]bool{}
			for _, k := range kept {
				if s, ok := k.(string); ok {
					keep[s] = true
				}
			}
			for _, t := range fc.current[key] {
				if (r.direction == "incoming") == (t.Direction == "incoming") && !keep[relValue(t)] {
					u.Remove = append(u.Remove, ident(t))
				}
			}
		}
	}
	add := inRelAdd + key
	w.relInputs = append(w.relInputs, add)
	t, ok, refusal := parse(add, values[add])
	if refusal != nil {
		return refusal
	}
	if ok {
		u.Add = append(u.Add, ident(t))
	}
	if len(u.Add) > 0 || len(u.Remove) > 0 {
		if fc.e == nil {
			w.relations[key] = relationsUpdate{Data: &u.Add}
		} else {
			w.relations[key] = u
		}
	}
	return nil
}

// relationRefusal maps the refusal of a write that sent relations. rela
// re-authorizes every target, and its answer for a missing target names the
// id; a missing, hidden and forbidden target must read the same. So a 403
// or 404, and a 400 or 422 with any problem that is not about a property or
// the body, become one invalid problem on each relation input, plus the
// property problems. Nil: the refusal is not about relations.
func relationRefusal(l Lang, subject string, w formWrite, err error) *halyard.Outcome {
	p := source.AsAPIError(err)
	if p == nil || len(w.relInputs) == 0 {
		return nil
	}
	var kept []halyard.Problem
	about := false
	switch p.Status {
	case http.StatusForbidden, http.StatusNotFound:
		about = true
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		if len(p.Errors) == 0 {
			about = true
		}
		for _, e := range p.Errors {
			ptr := e.Source.Pointer
			if strings.HasPrefix(ptr, "/properties/") || ptr == "/content" {
				kept = append(kept, halyard.Problem{Code: halyard.CodeInvalid, Path: valuesPointer(ptr),
					Subject: subject, Detail: cmp.Or(e.Message, e.Detail)})
				continue
			}
			about = true
		}
	}
	if !about {
		return nil
	}
	for _, name := range w.relInputs {
		kept = append(kept, halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/" + name, Subject: subject,
			Detail: T(l, errRelationTarget)})
	}
	return Refused(kept...)
}

// formWriteFailure handles relation privacy first, then maps field errors
// to the submitted inputs. Errors without an input stay on the form.
func formWriteFailure(lang Lang, subject string, w formWrite, err error) (*halyard.Outcome, error) {
	if r := relationRefusal(lang, subject, w, err); r != nil {
		return r, nil
	}
	o, werr := WriteOutcome(lang, subject, err)
	if o != nil {
		for i := range o.Refused {
			o.Refused[i].Path = valuesPointer(o.Refused[i].Path)
		}
	}
	return o, werr
}

func (fc *formCtx) saveEdit(ctx context.Context, s *halyard.Submit, w formWrite) (*halyard.Outcome, error) {
	patch := entityPatch{Properties: w.props, Unset: w.unset, Content: w.content}
	if len(w.relations) > 0 {
		patch.Relations = w.relations
	}
	if fc.e.Versions != nil {
		// The tokens the form showed (core 6.5), else the current ones.
		token := func(input, cur string) string {
			if t, ok := s.Preconditions[input]; ok {
				return t
			}
			return cur
		}
		pre := &v1.Preconditions{Properties: map[string]string{}}
		for name := range w.props {
			if t := token(inProp+name, fc.e.Versions.Properties[name]); t != "" {
				pre.Properties[name] = t
			}
		}
		for _, name := range w.unset {
			if t := token(inProp+name, fc.e.Versions.Properties[name]); t != "" {
				pre.Properties[name] = t
			}
		}
		if t := token(inContent, fc.e.Versions.Content); w.content != nil && t != "" && *w.content != fc.e.Content {
			pre.Content = &t
		} else if w.content != nil && *w.content == fc.e.Content {
			patch.Content = nil
		}
		// collectRelation computed a delta against the rebuilt form. Never
		// use the rebuild's token in place of the editor's snapshot. Rela
		// checks the same token again atomically with the patch.
		if len(w.relations) > 0 && fc.e.Versions.Relations != "" {
			for _, name := range w.relInputs {
				if _, sent := s.Values[name]; !sent {
					continue
				}
				t := s.Preconditions[name]
				if t != fc.e.Versions.Relations {
					return Refused(halyard.Problem{Code: halyard.CodeStale, Subject: s.Subject,
						Detail: T(fc.in, "Changed by someone else.")}), nil
				}
				pre.Relations = &t
			}
		}
		patch.Preconditions = pre
	}
	out, err := patchEntity(ctx, fc.in.API, fc.def.Plural, fc.addr, patch)
	if err != nil {
		return formWriteFailure(langOf(ctx), s.Subject, w, err)
	}
	if o := fc.attach(ctx, s, fc.addr, w); o != nil {
		return o, nil
	}
	o := Stored(s.Subject, out.Warnings)
	o.Dismiss = true
	return o, nil
}

// createBody is the body of POST /{plural}.
type createBody struct {
	World      string                     `json:"world,omitempty"`
	Properties map[string]any             `json:"properties"`
	Content    string                     `json:"content,omitempty"`
	Relations  map[string]relationsUpdate `json:"relations,omitempty"`
}

func (fc *formCtx) saveCreate(
	ctx context.Context, s *halyard.Submit, w formWrite, values map[string]any,
) (*halyard.Outcome, error) {
	body := createBody{World: fc.in.Target.Read.World, Properties: w.props}
	if w.content != nil {
		body.Content = *w.content
	} else if c, ok := fc.prefill[inContent].(string); ok && !fc.d.body {
		// A form without the body still saves the template's body or the
		// duplicated one, as the SPA does.
		body.Content = c
	}
	if len(w.relations) > 0 {
		body.Relations = w.relations
	}
	path := apiV1 + url.PathEscape(fc.def.Plural)
	if !fc.accept(ctx, values) {
		var dry v1.Entity
		dryBody := body
		dryBody.Relations = nil
		if err := fc.in.API.Do(ctx, http.MethodPost, path+"?dry_run=true", dryBody, &dry); err == nil && len(dry.Warnings) > 0 {
			if warnings := w.createWarnings(dry.Warnings); len(warnings) > 0 {
				return fc.warn(ctx, s.Subject, values, warnings), nil
			}
		}
	}
	var out v1.Entity
	if err := fc.in.API.Do(ctx, http.MethodPost, path, body, &out); err != nil {
		return formWriteFailure(langOf(ctx), s.Subject, w, err)
	}
	o := Stored(s.Subject, w.createWarnings(out.Warnings))
	for i := range o.Warnings {
		o.Warnings[i].Path = ""
	}
	if upload := fc.attach(ctx, s, out.ID, w); upload != nil {
		o.Warnings = append(o.Warnings, upload.Warnings...)
	}
	fc.created(o, &out)
	return o, nil
}

// created says where a create goes next. The form is a task: the create
// dismisses it. A duplicate then opens the copy in place of the original,
// as a conversion does: a push right after the dismiss left a client on
// the original. Space creates also open the item unless configured to
// stay. Other creates select the new item on the page below (spec 7,
// focus).
func (fc *formCtx) created(o *halyard.Outcome, e *v1.Entity) {
	q := fc.in.Target.Query
	o.Dismiss = true
	switch {
	case q.Get("copy") != "":
		o.To, o.Intent = EntityPath(fc.in, fc.d.typ, createdAddr(e)), "replace"
	case q.Get("after_create") == "open":
		o.To, o.Intent = EntityPath(fc.in, fc.d.typ, createdAddr(e)), "replace"
		// Create and add another uses Focus to recognize a successful create.
		o.Focus = e.ID
	default:
		o.Focus = e.ID
	}
	if q.Get("copy") == "" {
		// A create opened from a relation input fills that input (core
		// 6.5.2); any other client ignores the choice.
		o.Choice = &halyard.Choice{Value: relValue(relTarget{Type: fc.d.typ, ID: e.ID}), Label: cmp.Or(e.Title, e.ID)}
	}
}

// keepKey is the query key of the values "Create and add another" keeps
// for the next create: a token of [keptValues].
const keepKey = "keep"

// keptValues hold the values of the fields marked keep_on_add_another, by
// input name, bound to the principal, for the next create form.
var keptValues tokenStore[map[string]any]

// another turns the stored outcome o of "Create and add another" into a
// fresh create form in place of this one: the same path and query, so the
// template and the context stay, plus the values of the fields and
// relations marked keep_on_add_another.
func (fc *formCtx) another(ctx context.Context, o *halyard.Outcome, values map[string]any) {
	q := url.Values{}
	for k, v := range fc.in.Target.Query {
		if k != keepKey {
			q[k] = slices.Clone(v)
		}
	}
	kept := map[string]any{}
	for _, st := range fc.d.steps {
		for _, f := range st.fields {
			if v, ok := values[inProp+f.property]; ok && f.keep && !f.hidden {
				kept[inProp+f.property] = v
			}
		}
		for _, r := range st.relations {
			if !r.keep {
				continue
			}
			key := fc.wireKey(r)
			for _, v := range append(stringList(values[inRel+key]), stringList(values[inRelAdd+key])...) {
				// The create checked every target, so each parses.
				if t, ok := parseRelValue(v); ok {
					link := relPrefill(fc.schema, r.relation, r.direction == "incoming", t.Type, t.ID)
					if !slices.Contains(q[relPrefillKey], link) {
						q.Add(relPrefillKey, link)
					}
				}
			}
		}
	}
	if len(kept) > 0 {
		q.Set(keepKey, keptValues.put(principalOf(ctx), kept))
	}
	o.To, o.Intent, o.Dismiss, o.Focus = source.PathWith(formPath(fc.in.Target), q), "replace", false, ""
}

// createdAddr is the address of a created entity: the face rela wrote, from
// its self link, so a duplicated draft opens on the draft.
func createdAddr(e *v1.Entity) string {
	if e.Self != "" {
		if last, err := url.PathUnescape(e.Self[strings.LastIndex(e.Self, "/")+1:]); err == nil && last != "" {
			return last
		}
	}
	return e.ID
}

// warn refuses a create rela warns about and remembers its values: the
// same values sent again save anyway, as the SPA's "Save anyway" does.
func (fc *formCtx) warn(ctx context.Context, subject string, values map[string]any, warnings []v1.Warning) *halyard.Outcome {
	accepted.put(principalOf(ctx), valuesKey(fc.d, values))
	probs := make([]halyard.Problem, 0, len(warnings)+1)
	for _, wn := range warnings {
		probs = append(probs, halyard.Problem{Code: halyard.CodeInvalid, Subject: subject, Detail: wn.Detail})
	}
	probs = append(probs, halyard.Problem{Code: halyard.CodeInvalid, Subject: subject,
		Detail: T(fc.in, "Check the warnings, then press Create again to save anyway.")})
	return Refused(probs...)
}

// accept reports whether the user was warned about these values and sent
// them again; it uses up the mark.
func (fc *formCtx) accept(ctx context.Context, values map[string]any) bool {
	return takeValue(&accepted, principalOf(ctx), valuesKey(fc.d, values))
}

// valuesKey identifies a create: the form and its values.
func valuesKey(d formDef, values map[string]any) string {
	b, _ := json.Marshal(values) // map keys are sorted
	return d.id + "\x00" + d.typ + "\x00" + string(b)
}

// valuesPointer maps a rela pointer (/properties/x or /fields/x) to the
// form input it came from.
func valuesPointer(ptr string) string {
	for _, pre := range []string{"/properties/", "/fields/"} {
		if rest, ok := strings.CutPrefix(ptr, pre); ok {
			name, _, _ := strings.Cut(rest, "/")
			return "/values/" + inProp + name
		}
	}
	if ptr == "/content" {
		return "/values/" + inContent
	}
	return ""
}

// formPath is the Halyard path of t without its query.
func formPath(t Target) string {
	var b strings.Builder
	if t.Space != "" {
		b.WriteString("/s/" + url.PathEscape(t.Space))
	}
	for _, s := range t.Segs {
		b.WriteString("/" + url.PathEscape(s))
	}
	if b.Len() == 0 {
		return "/"
	}
	return b.String()
}

// PreviewForm builds a sample with the same field, widget and body mapping
// as the installed app. There is no host, record data or save action.
func PreviewForm(p *halyard.Page, cfg *v1.Config, schema *v1.Schema, id string) (*halyard.Page, error) {
	d, ok := configForm(cfg, id)
	if !ok {
		return nil, server.ErrNotFound
	}
	fc := formCtx{in: Input{Config: cfg}, schema: schema, d: d, def: schema.Entities[d.typ],
		props: map[string]fieldRef{}, rels: map[string]formRelation{}, files: map[string]bool{}, fixed: map[string]any{}}
	fc.buildInputs()
	for i := range fc.inputs {
		in := &fc.inputs[i]
		in.Suggest = nil
		if in.Type == "relation" || in.Type == "file" {
			in.Placeholder = map[string]string{"relation": "Choose a record", "file": "Choose a file"}[in.Type]
			in.Type = "text"
			in.Source = ""
			in.Readonly = true
			in.Required = false
		}
	}
	p.Title = d.title
	p.Blocks, p.Markup = formBlocks("preview", p.Title, nil, nil, fc.inputs)
	return p, nil
}

// rela attaches files after create. A staged upload resolves only the missing
// property warning for that file. attach reports any actual upload failure.
func (w formWrite) createWarnings(warnings []v1.Warning) []v1.Warning {
	return slices.DeleteFunc(slices.Clone(warnings), func(v v1.Warning) bool {
		name, ok := strings.CutPrefix(v.Path, "/properties/")
		return ok && v.Code == "required_property_unset" && w.files[name] != ""
	})
}
