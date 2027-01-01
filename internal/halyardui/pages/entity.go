package pages

import (
	"context"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
	"github.com/sourcehaven-bv/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
)

// Block and markup ids of the entity page.
const (
	entityBlock   = "entity"
	presenceBlock = "presence"
	bodyBlock     = "body"
	propsTab      = "tab:props"
	commentsTab   = "tab:comments"
)

// maxPeople is the vocabulary cap on presence@1 people.
const maxPeople = 50

// entityCtx is what one build of an entity page read.
type entityCtx struct {
	libraryApp   bool
	libraryPanel bool
	in           Input
	schema       *v1.Schema
	typ          string
	def          v1.EntityType
	plural       string
	// addr is the entity address from the path, face included.
	addr string
	view *v1.ViewResponse
	e    *v1.Entity
	// past is true for a read at an earlier instant: nothing is editable.
	past bool
	// comments are the comments the build read, if rela keeps any.
	comments []comment
	// rowRefs are the rows of rows properties by block id.
	rowRefs map[string]rowRef
	// hasComments is set when rela keeps comments for the entity and the
	// page read them; the page then watches the thread.
	hasComments bool
	// commands are the commands rela offers on the page, by id.
	commands map[string]command
}

// EntityPath is the Halyard path of the entity of type typ and address addr,
// inside the space of in. A type with a custom entity page opens there, as
// the SPA does; else the generic entity page.
func EntityPath(in Input, typ, addr string) string {
	return inSpace(in.Target.Space, entityRel(in, typ)+url.PathEscape(addr))
}

// entityRel is the space-relative path prefix of an entity of type typ,
// up to and including the "/" before its address. An item screen of
// `ui.sail` for the type wins over a configured page.
func entityRel(in Input, typ string) string {
	if sc := in.Sail.ItemScreen(typ); sc != "" {
		return "/screen/" + url.PathEscape(sc) + "/"
	}
	if page := entityPageOf(in.Config, typ); page != "" {
		return "/p/" + url.PathEscape(page) + "/"
	}
	return "/entity/" + url.PathEscape(typ) + "/"
}

// entityPageOf is the id of the first custom page, by id, that shows one
// entity of type typ; empty when there is none.
func entityPageOf(cfg *v1.Config, typ string) string {
	if cfg == nil {
		return ""
	}
	for _, id := range slices.Sorted(maps.Keys(cfg.Pages)) {
		if cfg.Pages[id].EntityType == typ {
			return id
		}
	}
	return ""
}

// loadEntity reads the schema and the entity view for in. An unknown type,
// a missing and a hidden entity are all [server.ErrNotFound].
func loadEntity(ctx context.Context, in Input, typ, addr string) (*entityCtx, error) {
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return nil, ReadError(err)
	}
	def, ok := schema.Entities[typ]
	if !ok || def.Plural == "" {
		return nil, server.ErrNotFound
	}
	view, err := readView(ctx, in.API, typ, addr, in.Target.Read)
	if err != nil {
		return nil, ReadError(err)
	}
	return &entityCtx{
		libraryApp:   ctx.Value(appLibraryKey{}) != nil,
		libraryPanel: ctx.Value(appLibraryKey{}) != nil && in.Target.Query.Get(panelParam) == "1",
		in:           in, schema: schema, typ: typ, def: def, plural: def.Plural, addr: addr,
		view: view, e: &view.Entry, past: in.Target.Read.AsOf != "",
	}, nil
}

// writeAddr is the address of the face on screen, for a write. rela
// refuses a write on a bare id when the entity has more than one face
// (face_required), so a write names the face the page shows.
func (ec *entityCtx) writeAddr() string {
	if face, _ := ec.servedFace(); face != "" && !strings.Contains(ec.addr, "@") {
		return ec.addr + "@" + face
	}
	return ec.addr
}

func buildEntity(ctx context.Context, in Input) (Built, error) {
	if in.Target.Query.Get("channel") != "" {
		return buildChannels(ctx, in)
	}
	ec, err := loadEntity(ctx, in, in.Args["type"], in.Args["id"])
	if err != nil {
		return Built{}, err
	}
	pg := ec.page(ctx)
	pg.page.Facts = itemFacts(in, ec.schema, ec.typ, ec.e, in.Sail.Facts(ec.typ, ""))
	b := Built{Page: pg.page, Submit: (&entitySubmit{ec: ec, fields: pg.fields, edges: pg.edges, links: pg.links, files: pg.files,
		toggles: pg.toggles, ordered: pg.ordered, autos: pg.autos}).submit}
	if !ec.past {
		b.Live = []uihost.LiveSub{
			{Key: "view", Path: entityViewPath(ec.typ, ec.addr, in.Target.Read)},
			{Key: "presence", Path: presencePath(ec.plural, ec.writeAddr())},
		}
		if ec.hasComments {
			b.Live = append(b.Live, uihost.LiveSub{Key: "comments", Path: commentsPath(ec.typ, ec.addr)})
		}
	}
	return b, nil
}

// fieldRef is what a field action edits: the property and its input kind.
type fieldRef struct {
	prop v1.PropertyDef
	kind propKind
}

// pageBuild collects the parts of an entity page.
type pageBuild struct {
	detail  detailLayout
	toggles map[string]linkedToggle
	ordered map[string]sectionPosition
	page    *halyard.Page
	fields  map[string]fieldRef
	// tabs in display order, each with its blocks.
	tabs []tabBuild
	// edges are the unlinkable rows by block id; links the linkable
	// sections by markup id.
	edges map[string]relEdge
	links map[string]sectionRel
	// files are the attachment blocks by block id.
	files map[string]fileRef
	// autos are the autosave forms of the properties sections by action id.
	autos map[string]autoForm
}

type tabBuild struct {
	collapsed    bool
	relationList string
	id, label    string
	count        int64
	blocks       []halyard.Block
	groups       []halyard.Markup
	// forms are the autosave forms of the tab's properties sections.
	forms []halyard.Markup
}

func (ec *entityCtx) title() string {
	if ec.e.Title != "" && ec.e.Title != ec.e.ID {
		return ec.e.Title
	}
	if s, ok := ec.e.Properties[ec.def.Primary].(string); ok && s != "" && s != ec.e.ID {
		return s
	}
	return T(ec.in, "Untitled")
}

func (ec *entityCtx) typeLabel() string {
	if ec.def.Label != "" {
		return ec.def.Label
	}
	return humanize(ec.typ)
}

// editable reports whether the user may write property name: rela allows
// updates and the field verdict does not refuse it.
func (ec *entityCtx) editable(name string) bool {
	return !ec.past && writable(ec.e, name)
}

func writable(e *v1.Entity, name string) bool {
	if !e.Actions["update"] {
		return false
	}
	if e.FieldAffordances == nil {
		return true
	}
	f, ok := (*e.FieldAffordances)[name]
	return !ok || f.Writable == nil || *f.Writable
}

func (ec *entityCtx) versions() map[string]string {
	if ec.e.Versions == nil {
		return nil
	}
	return ec.e.Versions.Properties
}

func (ec *entityCtx) page(ctx context.Context) *pageBuild {
	title := ec.title()
	pb := &pageBuild{detail: ec.detailLayout(),
		page: &halyard.Page{
			Title: title, Subject: entityBlock, Lens: vocab.TypeItemV1,
			Classes: map[string]halyard.Class{},
		},
		fields: map[string]fieldRef{},
	}
	// presence@1 is a lead block: it stands before the header.
	if av, ok := ec.presence(ctx); ok {
		pb.page.Blocks = append(pb.page.Blocks, av)
	}
	pb.page.Blocks = append(pb.page.Blocks, ec.header(pb))
	if n, ok := typeNotice(ec.def); ok {
		pb.page.Blocks = append(pb.page.Blocks, n)
	}
	if n, ok := ec.faceNotice(); ok {
		pb.page.Blocks = append(pb.page.Blocks, n)
	}
	commentable := ec.def.Commentable || ec.e.CommentCount != nil
	if commentable {
		// The body's marks (core 3.1) need the thread before the sections.
		ec.comments, ec.hasComments = ec.readComments(ctx)
	}
	ec.sections(pb)
	ec.mentionedBy(ctx, pb)
	ec.toolbar(ctx, pb)
	// The inspector has little room for a second copy of recent history.
	panelHistory := ec.in.Target.Query.Get(panelParam) == "1" && slices.ContainsFunc(pb.page.Actions, func(a halyard.Action) bool {
		return a.ID == "history" && a.To != ""
	})
	if !panelHistory && ec.in.Sail != nil && ec.in.Sail.HideChanges != nil && !*ec.in.Sail.HideChanges {
		ec.changesSection(ctx, pb)
	}
	if commentable && !ec.in.separateComments {
		ec.commentsTab(ctx, pb)
	}
	pb.layout()
	ec.exports(ctx, pb)
	ec.fieldActions(pb)
	for _, c := range ec.rowClasses(pb) {
		id := "open:" + strings.TrimPrefix(c, "t:")
		t, _, _ := strings.Cut(c[2:], ":")
		pb.page.Actions = append(pb.page.Actions, halyard.Action{Kind: halyard.KindOpen,
			ID: id, Label: T(ctx, "Open"),
			Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{
				Selector: map[string]string{"class": c}}},
			To: inSpace(ec.in.Target.Space, entityRel(ec.in, t)+"{props.key}"),
		})
	}
	return pb
}

// header is the subject block: the title, the key, the primary property
// as an editable field, then the type, the lease and the face as fields.
func (ec *entityCtx) header(pb *pageBuild) halyard.Block {
	h := rec{Key: ec.e.ID, Fields: []baseline.Field{}}
	b := halyard.Block{ID: entityBlock, Type: vocab.TypeRecordV1, Label: ec.title()}
	if p := ec.def.Primary; p != "" {
		f := baseline.Field{Label: propLabel(ec.def.Properties[p], p),
			Value: displayValue(ec.in.Lang, ec.schema, ec.def.Properties[p], ec.e.Properties[p])}
		if ec.editable(p) && pb.addField(ec, p, "") {
			f.Field = p
			b.Class = entityBlock
			pb.page.Classes[entityBlock] = halyard.Class{Edit: []string{p}}
			if t := ec.versions()[p]; t != "" {
				b.V = map[string]string{p: t}
			}
		}
		// The primary value is the header's label already; a field with the
		// same text draws it twice (as body text on iOS). The field action
		// and the class's edit entry stay, so the title can still be edited
		// on the header.
		if f.Value != b.Label {
			h.Fields = append(h.Fields, f)
		}
	}
	// These keys start with _ so they cannot clash with a property's key.
	if !ec.libraryApp {
		h.field("_kind", T(ec.in, "Kind"), ec.typeLabel())
	}
	if l := ec.e.Lease; l != nil {
		h.field("_lease", T(ec.in, "Lease"), leaseText(ec.in.Lang, l))
		h.Tone = vocab.ToneWaiting
	}
	if o := ec.view.Entry.World; o != nil && o.Via == "fallback-default" {
		h.field("_face", T(ec.in, "Face"), T(ec.in, "Shown from the default face"))
	}
	if len(pb.detail.summary) > 0 {
		ec.addDetailFields(pb, &b, &h, pb.detail.summary)
	}
	if len(ec.in.Sail.Style(ec.typ).Detail) > 0 {
		// A named class lets presentation clients distinguish a reading
		// header even when its optional values are all empty.
		const reading = "detail:subject"
		pb.page.Classes[reading] = pb.page.Classes[entityBlock]
		delete(pb.page.Classes, entityBlock)
		b.Class = reading
	}
	b.Props, b.Decor = h.props(), h.decor()
	return b
}

func leaseText(lang Lang, l *v1.EntityLease) string {
	who := l.User
	if l.Tool != "" {
		who += " (" + l.Tool + ")"
	}
	if l.Label != "" {
		return Tf(lang, "Being edited by %s: %s", who, l.Label)
	}
	return Tf(lang, "Being edited by %s", who)
}

// addField records property name as editable on the page and reports
// whether it has an input kind a field action can offer.
func (pb *pageBuild) addField(ec *entityCtx, name, widget string) bool {
	prop, ok := ec.def.Properties[name]
	if !ok {
		return false
	}
	k := kindOf(ec.schema, prop, widget)
	if k == kindFile || k == kindNone || k == kindExternalRef {
		return false
	}
	if old, seen := pb.fields[name]; seen {
		return old.kind == k
	}
	pb.fields[name] = fieldRef{prop: prop, kind: k}
	return true
}

// presence is the presence@1 block of the other viewers rela reports, if
// any. Page reads never register presence: the page's stream does that.
func (ec *entityCtx) presence(ctx context.Context) (halyard.Block, bool) {
	if ec.past {
		return halyard.Block{}, false
	}
	pr := readPresence(ctx, ec.in.API, ec.plural, ec.writeAddr())
	if len(pr.Viewers) == 0 && pr.More == 0 {
		return halyard.Block{}, false
	}
	av := vocab.PresenceV1{People: []vocab.Person{}}
	for _, v := range pr.Viewers {
		if len(av.People) == maxPeople-1 {
			break
		}
		av.People = append(av.People, vocab.Person{Name: v.User, Detail: v.Tool, Agent: isAgentTool(v.Tool)})
	}
	if rest := pr.More + len(pr.Viewers) - len(av.People); rest > 0 {
		av.People = append(av.People, vocab.Person{Name: strconv.Itoa(rest) + " more"})
	}
	return halyard.Block{ID: presenceBlock, Type: vocab.TypePresenceV1, Label: T(ctx, "Also here"), Props: av.Encode()}, true
}

func isAgentTool(tool string) bool {
	t := strings.ToLower(tool)
	return strings.Contains(t, "agent") || strings.Contains(t, "mcp") || strings.Contains(t, "claude")
}

// sections turns the view's sections into tabs: the sections without a
// heading go to the Properties tab, each section with a heading is a tab of
// its own.
func (ec *entityCtx) sections(pb *pageBuild) {
	props := tabBuild{id: propsTab, count: -1}
	for i, s := range ec.view.Sections {
		var blocks []halyard.Block
		var groups, forms []halyard.Markup
		// Only entry content owns the body editor and its actions.
		// Content collected by a traversal belongs to the related rows.
		entryBody := s.Display == "content" && (s.Source == "" || s.Source == "entry")
		if entryBody && !bodyEnabled(ec.in.Config, ec.typ) && s.Content == "" && ec.e.Content == "" {
			continue
		}
		switch {
		case s.Display == "properties":
			s.Fields = pb.detail.remaining(i, s.Fields)
			if len(s.Fields) == 0 && len(ec.view.Sections[i].Fields) > 0 {
				continue
			}
			blocks, forms = ec.propertiesBlocks(pb, i, s)
		case entryBody && ec.editingBody():
			blocks, forms = ec.bodyEditor(pb, s)
		case entryBody:
			blocks = append(blocks, ec.bodyBlock(pb, s))
		default:
			blocks, groups = ec.rowBlocks(pb, i, s)
			section := ""
			if s.Heading != "" {
				section = "tab:" + ec.sectionKey(i)
			}
			ec.relationActions(pb, i, section, blocks)
			ec.sectionOrder(pb, i, s, blocks)
			ec.linkedActions(pb, s, blocks)
		}
		if s.Heading == "" {
			props.blocks = append(props.blocks, blocks...)
			props.groups = append(props.groups, groups...)
			props.forms = append(props.forms, forms...)
			continue
		}
		t := tabBuild{id: "tab:" + ec.sectionKey(i), label: s.Heading, blocks: blocks, groups: groups, forms: forms}
		if s.Source != "" && s.Source != "entry" && len(s.Tree) == 0 && len(groups) == 0 && (s.Display == "list" || s.Display == "cards" || s.Display == "table") {
			style := ec.in.Sail.Style(ec.typ)
			t.relationList = style.Relations[s.Source]
			if _, ok := style.TaskSections[s.Source]; ok && s.Display == "table" {
				t.relationList = "list"
			}
			if s.Source == style.ParentLine && s.Display == "cards" && len(blocks) > 0 && !s.Truncated && !s.Incomplete {
				// Place the relation before the subject. Retain the section ID for
				// link actions and the record keys for navigation and unlink.
				head := slices.IndexFunc(pb.page.Blocks, func(b halyard.Block) bool { return b.ID == entityBlock })
				if head >= 0 {
					pb.page.Blocks = slices.Insert(pb.page.Blocks, head, blocks...)
					m := inlineRelations(t.id, t.label, blocks)
					pb.page.Markup = append(pb.page.Markup, m)
					continue
				}
			}
		}
		t.count = int64(len(blocks))
		if s.Display == "properties" || entryBody || s.Truncated || s.Incomplete {
			t.count = -1
		}
		if len(blocks) == 0 {
			placeholder := emptyBlock(ec.in.Lang, t.id, s.EmptyMessage)
			// A compact reader may omit a default placeholder. Never make
			// the client infer emptiness from translated text.
			if s.Source != "" && s.Source != "entry" && s.EmptyMessage == "" &&
				!s.Incomplete && !s.Truncated && len(ec.in.Sail.Style(ec.typ).Detail) > 0 &&
				(s.Display == "cards" || s.Display == "list" || s.Display == "table") {
				placeholder.Class = "detail:empty"
				pb.page.Classes[placeholder.Class] = halyard.Class{}
			}
			t.blocks = []halyard.Block{placeholder}
			t.count = 0
		}
		pb.tabs = append(pb.tabs, t)
	}
	ec.appendDetails(pb, &props)
	if len(props.blocks) > 0 {
		pb.tabs = append([]tabBuild{props}, pb.tabs...)
	}
}

// sectionKey is the key of section i in block and markup ids: its section
// id, with the index added when another section has the same id (an
// outgoing and an incoming relation may share a heading), or "s<i>".
func (ec *entityCtx) sectionKey(i int) string {
	id := ec.view.Sections[i].SectionID
	if id == "" {
		return "s" + strconv.Itoa(i)
	}
	for j, o := range ec.view.Sections {
		if j != i && o.SectionID == id {
			return id + "-" + strconv.Itoa(i)
		}
	}
	return id
}

func emptyBlock(l Lang, tab, message string) halyard.Block {
	if message == "" {
		message = T(l, "None")
	}
	return halyard.Block{ID: "empty:" + tab, Type: baseline.TypeEntryV1, Label: message,
		Props: baseline.EntryV1{Fields: []baseline.Field{}}.Encode()}
}

// propertiesBlocks are the blocks and markup of a properties section: the
// autosave form of its live inputs (core 6.5.4), a record@1 of its other
// fields, then a text@1 per long-text field with a value, which shows it
// as Markdown, as the SPA does. Fields edited by a field action carry
// their key, and each block carries their version tokens.
func (ec *entityCtx) propertiesBlocks(pb *pageBuild, i int, s v1.ViewSection) ([]halyard.Block, []halyard.Markup) {
	var out []halyard.Block
	var short []v1.SectionField
	var files []halyard.Block
	var inputs []formInput
	refs := map[string]fieldRef{}
	var relations []halyard.Markup
	for j, f := range s.Fields {
		if f.Relation != "" {
			if blocks, m, ok := ec.relationField(pb, i, j, f); ok {
				out = append(out, blocks...)
				relations = append(relations, m)
				continue
			}
		}
		if ec.in.Sail.Style(ec.typ).SingleColumn {
			f.Span = 0
		}
		if ref, ok := ec.autoInput(f); ok {
			if _, seen := refs[f.Property]; seen {
				continue
			}
			if in, ok := ec.fieldInputOf(f.Property, ref.prop, f.Widget); ok {
				in.Name, in.Label = f.Property, cmpOr(f.Label, in.Label)
				in.Span = f.Span
				refs[f.Property] = ref
				inputs = append(inputs, in)
				continue
			}
		}
		if f.Property != "" && !f.Inaccessible && ec.def.Properties[f.Property].Rows != nil {
			out = append(out, ec.rowsBlocks(pb, i, f)...)
			continue
		}
		if f.Property != "" && !f.Inaccessible && kindOf(ec.schema, ec.def.Properties[f.Property], f.Widget) == kindFile {
			files = append(files, ec.fileBlocks(pb, i, f)...)
			continue
		}
		if f.Property == "" || f.Inaccessible || len(f.Values) == 0 ||
			kindOf(ec.schema, ec.def.Properties[f.Property], f.Widget) != kindLongText {

			short = append(short, f)
			continue
		}
		out = append(out, ec.longTextBlock(pb, i, f))
	}
	display, rows := ec.displayFields(pb, i, short)
	out = append(display, out...)
	// Name an unheaded editor after the record it edits. Clients can
	// then fold the repeated heading and its indentation into the page.
	label := cmpOr(s.Heading, pb.page.Title)
	form, markup := ec.sectionForm(pb, i, label, refs, inputs)
	// Keep the required form name for autosave and assistive technology.
	if s.Heading == "" {
		for j := range markup {
			if markup[j].Kind == baseline.TypeFormV1 {
				markup[j].Decor = append(markup[j].Decor, halyard.Decoration{Name: vocab.TypeImpliedV1, Props: vocab.ImpliedV1{}.Encode()})
			}
		}
	}
	return append(append(form, out...), files...), slices.Concat(markup, rows, relations)
}

// longTextBlock is a long-text field as text@1 with its value as Markdown.
func (ec *entityCtx) longTextBlock(pb *pageBuild, i int, f v1.SectionField) halyard.Block {
	text := strings.Join(f.Values, "\n\n")
	id := "prop:" + ec.sectionKey(i) + ":" + f.Property
	b := halyard.Block{ID: id, Type: vocab.TypeTextV1, Label: f.Label,
		Props: vocab.TextV1{Text: text, Markdown: text}.Encode()}
	if f.Render != "display" && ec.editable(f.Property) && pb.addField(ec, f.Property, f.Widget) {
		b.Class = id
		pb.page.Classes[id] = halyard.Class{Edit: []string{f.Property}}
		if t := ec.versions()[f.Property]; t != "" {
			b.V = map[string]string{f.Property: t}
		}
	}
	return b
}

// displayFields keeps neighbouring full-width values together in a
// record. A field with a partial width needs its own grid cell.
func (ec *entityCtx) displayFields(pb *pageBuild, i int, fields []v1.SectionField) ([]halyard.Block, []halyard.Markup) {
	base := "props:" + ec.sectionKey(i)
	var spans []int
	var blocks []halyard.Block
	for start := 0; start < len(fields); {
		end := start + 1
		span := fields[start].Span
		if span == 0 {
			for end < len(fields) && fields[end].Span == 0 {
				end++
			}
		}
		id := base
		if start > 0 {
			id = "props:cell:" + strconv.Itoa(i) + ":" + strconv.Itoa(start)
		}
		b := ec.propertiesBlock(pb, id, fields[start:end])
		blocks = append(blocks, b)
		spans = append(spans, span)
		start = end
	}
	return blocks, fieldRows("", spans, blocks)
}

// propertiesBlock is a record@1 of the section's fields. Editable fields
// carry their key, and the block carries their version tokens.
func (ec *entityCtx) propertiesBlock(pb *pageBuild, id string, fields []v1.SectionField) halyard.Block {
	// record@1 rather than entry@1: it carries field looks, so an enum
	// value shows as its colored tag, as in the SPA. It falls back to
	// entry@1.
	entry := rec{Fields: []baseline.Field{}}
	b := halyard.Block{ID: id, Label: T(ec.in, "Properties"), Type: vocab.TypeRecordV1}
	ec.addDetailFields(pb, &b, &entry, fields)
	b.Props, b.Decor = entry.props(), entry.decor()
	return b
}

func (ec *entityCtx) addDetailFields(pb *pageBuild, b *halyard.Block, entry *rec, fields []v1.SectionField) {
	vals := newValuesIn(ec.schema, ec.in)
	keyed := map[string]bool{}
	var lk FieldLook
	var edit []string
	v := map[string]string{}
	for _, f := range fields {
		if f.Inaccessible {
			entry.Fields = append(entry.Fields, baseline.Field{Label: f.Label, Value: T(ec.in, "Encrypted")})
			continue
		}
		if f.Relation != "" {
			titles := make([]string, 0, len(f.Targets))
			for _, t := range f.Targets {
				titles = append(titles, t.Title)
			}
			entry.Fields = append(entry.Fields, baseline.Field{Label: f.Label, Value: strings.Join(titles, ", ")})
			continue
		}
		bf := withRaw(ec.in.Lang, baseline.Field{Label: f.Label, Value: ec.fieldText(f)}, ec.def.Properties[f.Property].Type, f.Values)
		if f.Property != "" && !keyed[f.Property] {
			keyed[f.Property] = true
			bf.Field = f.Property
			before := len(lk.Looks)
			value := ec.e.Properties[f.Property]
			vals.Decorate(ec.typ, f.Property, value, &lk)
			if len(lk.Looks) == before && len(f.Values) > 0 && (b.ID == entityBlock || strings.HasPrefix(b.ID, "detail:")) {
				prop := ec.def.Properties[f.Property]
				if choices := propValues(ec.schema, prop); !prop.List && len(choices) > 0 {
					look := vocab.ColorLook(f.Property, vocab.SlotOf(choices, scalarText(value)))
					look.Tone = vals.Tone(ec.typ, f.Property, value)
					lk.Looks = append(lk.Looks, look)
				}
			}
		}
		if bf.Field != "" && f.Render != "display" && ec.editable(f.Property) && pb.addField(ec, f.Property, f.Widget) {
			edit = append(edit, f.Property)
			if t := ec.versions()[f.Property]; t != "" {
				v[f.Property] = t
			}
		}
		entry.Fields = append(entry.Fields, bf)
	}
	entry.look(lk)
	if len(edit) > 0 {
		b.Class = b.ID
		class := pb.page.Classes[b.ID]
		class.Edit = append(class.Edit, edit...)
		pb.page.Classes[b.ID] = class
	}
	if len(v) > 0 {
		if b.V == nil {
			b.V = v
		} else {
			maps.Copy(b.V, v)
		}
	}
}

// fieldText is the display text of a section field: enum values as their
// labels, "None" for no value.
func (ec *entityCtx) fieldText(f v1.SectionField) string {
	if len(f.Values) == 0 {
		return T(ec.in, "None")
	}
	prop := ec.def.Properties[f.Property]
	return displayValue(ec.in.Lang, ec.schema, prop, f.Values)
}

const bodyEditParam = "edit_body"

func (ec *entityCtx) editingBody() bool {
	q := ec.in.Target.Query
	return q.Get(panelParam) == "1" && q.Get(bodyEditParam) == "1" && !ec.past && ec.e.Actions["update"]
}

func (ec *entityCtx) bodyPath(edit bool) string {
	t := ec.in.Target
	q := cloneQuery(t.Query)
	q.Del(bodyEditParam)
	if edit {
		q.Set(bodyEditParam, "1")
	}
	return queryWith(formPath(t), q)
}

func (ec *entityCtx) bodyInput(content string) formInput {
	return formInput{Name: "content", Label: T(ec.in, "Description"), Type: "longtext",
		Format: formatMarkdown, Value: content, Suggest: mentionSuggest(ec.in.Target.Space)}
}

// Keep the editor at the position of the original Markdown section. Use
// the complete source including any heading stripped for display.
func (ec *entityCtx) bodyEditor(pb *pageBuild, s v1.ViewSection) ([]halyard.Block, []halyard.Markup) {
	const id = "form:body"
	var versions map[string]string
	if v := ec.e.Versions; v != nil && v.Content != "" {
		versions = map[string]string{"content": v.Content}
	}
	scope := halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: id}}
	pb.page.Actions = append(pb.page.Actions,
		halyard.Action{ID: "body", Label: T(ec.in, "Save"), Kind: halyard.KindSubmit, Weight: "main",
			Scope: scope, Form: id, Touches: []string{"content"}},
		halyard.Action{ID: "cancel-body", Label: T(ec.in, "Cancel"), Kind: halyard.KindSubmit,
			Scope: scope, Form: id})
	label := orStr(s.Heading, T(ec.in, "Description"))
	return formBlocks(id, label, versions, nil, []formInput{ec.bodyInput(orStr(s.Content, ec.e.Content))})
}

// bodyBlock is the Markdown body as text@1. The edit action is a block
// action on it; its version token is the content token.
func (ec *entityCtx) bodyBlock(pb *pageBuild, s v1.ViewSection) halyard.Block {
	content := s.Content
	if content == "" {
		content = ec.e.Content
	}
	label, shown := leadHeading(content)
	empty := strings.TrimSpace(content) == ""
	text := vocab.TextV1{Text: shown, Markdown: shown}
	if empty {
		// A placeholder in place of an empty body, so the block says what
		// is missing rather than showing only its menu.
		none := T(ec.in, "No description yet")
		text = vocab.TextV1{Text: none, Markdown: "_" + none + "_"}
	}
	b := halyard.Block{ID: bodyBlock, Type: vocab.TypeTextV1, Label: orStr(label, T(ec.in, "Description")),
		Props: text.Encode()}
	if b.Label == s.Heading || label == "" && !empty && len(ec.in.Sail.Style(ec.typ).Detail) > 0 {
		b.Label = ""
	}
	if ec.e.Versions != nil && ec.e.Versions.Content != "" {
		b.V = map[string]string{"content": ec.e.Versions.Content}
	}
	var acts []string
	if ec.quotable() && !empty {
		b.Marks = ec.commentMarks(pb.page, content, shown)
		acts = append(acts, actQuote)
		pb.page.Actions = append(pb.page.Actions, ec.quoteActions()...)
	}
	if !ec.past && ec.e.Actions["update"] {
		editLabel := T(ec.in, "Edit description")
		if empty {
			editLabel = T(ec.in, "Add description")
		}
		acts = append(acts, "body")
		if sameTasks(shown, ec.e.Content) && len(vocab.Tasks(shown)) > 0 {
			// Task ticks (vocabulary 5.3): the boxes the client draws are
			// those of the stored body, so an index means the same item.
			acts = append(acts, actTick)
			// A client that draws no boxes sends the tick without values;
			// the action form page then asks which item (vocabulary 5.3).
			var items []choice
			for i, t := range vocab.Tasks(shown) {
				box := "☐ "
				if t.Done {
					box = "☑ "
				}
				items = append(items, choice{Value: strconv.Itoa(i), Label: box + t.Text})
			}
			pb.page.Actions = append(pb.page.Actions, withForm(halyard.Action{
				ID: actTick, Label: T(ec.in, "Tick a checklist item"), Kind: halyard.KindSubmit,
				Scope:   halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{ID: bodyBlock}},
				Touches: []string{"content"}, Props: map[string]any{"tick": true},
			}, formInput{Name: "task", Label: T(ec.in, "Checklist item"), Type: "choice", Required: true, Choices: items}))
		}
		edit := halyard.Action{ID: "body", Label: editLabel, Key: "b",
			Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{ID: bodyBlock}},
			Props: map[string]any{"icon": "edit"}}
		if ec.in.Target.Query.Get(panelParam) == "1" {
			edit.Kind, edit.To = halyard.KindOpen, ec.bodyPath(true)
		} else {
			edit.Kind, edit.Touches = halyard.KindSubmit, []string{"content"}
			edit = editForm(edit, ec.bodyInput(content))
		}
		pb.page.Actions = append(pb.page.Actions, edit)
	}
	if len(acts) > 0 {
		b.Class = bodyBlock
		pb.page.Classes[bodyBlock] = halyard.Class{Actions: acts}
	}
	return b
}

// leadHeading splits a body that opens with an ATX heading ("## Text")
// into the heading's text and the rest. A client draws the block label as
// the body's heading, so the label takes the heading's place and the
// heading is not drawn twice. A body without one gives "" and the body.
func leadHeading(content string) (string, string) {
	rest := strings.TrimLeft(content, " \t\r\n")
	line, after, _ := strings.Cut(rest, "\n")
	hashes := len(line) - len(strings.TrimLeft(line, "#"))
	if hashes == 0 || hashes > 6 || (len(line) > hashes && line[hashes] != ' ' && line[hashes] != '\t') {
		return "", content
	}
	text := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(line[hashes:]), "#"))
	if text == "" {
		return "", content
	}
	return text, strings.TrimLeft(after, "\r\n")
}

// rowClass is the class of a related row of entity type t; the open action
// of t selects it.
func rowClass(t string) string { return "t:" + t }

// A type label distinguishes neighbours only in mixed collections. Count
// visible entities across groups and tree levels, never inaccessible targets.
func mixedLinks(s v1.ViewSection) bool {
	types := map[string]bool{}
	for _, e := range s.Entities {
		types[e.Type] = true
	}
	for _, g := range s.Groups {
		for _, e := range g.Entities {
			types[e.Type] = true
		}
	}
	var visit func([]v1.ViewTreeNode)
	visit = func(nodes []v1.ViewTreeNode) {
		for _, n := range nodes {
			types[n.Entity.Type] = true
			visit(n.Children)
		}
	}
	visit(s.Tree)
	delete(types, "")
	return len(types) > 1 && !slices.Contains(s.Hide, v1.SectionHideType)
}

// rowBlocks are the related rows of a relation section, as record@1 blocks, and
// group@1 markup for a grouped section.
func (ec *entityCtx) rowBlocks(pb *pageBuild, i int, s v1.ViewSection) ([]halyard.Block, []halyard.Markup) {
	prefix := "r:" + ec.sectionKey(i) + ":"
	showType := mixedLinks(s)
	var blocks []halyard.Block
	seen := map[string]bool{}
	add := func(b halyard.Block, typ string) {
		if seen[b.ID] {
			return
		}
		seen[b.ID] = true
		if typ != "" {
			if d, ok := vocab.Icon(iconOf(ec.in.Sail.Style(typ).Icon)); ok {
				b.Decor = append(b.Decor, d)
			}
			b.Class = rowClass(typ)
			pb.page.Classes[b.Class] = halyard.Class{}
		}
		blocks = append(blocks, b)
	}
	addEntities := func(es []v1.ViewEntity) {
		for _, e := range es {
			b := ec.entityRow(prefix, e, showType)
			if s.Display == "content" && e.Content != "" {
				b.Props["text"] = e.Content
			}
			add(b, e.Type)
		}
	}
	addRows := func(rows []v1.ViewRow, cols []v1.ViewColumn) {
		for _, r := range rows {
			if task, ok := ec.in.Sail.Style(ec.typ).TaskSections[s.Source]; ok && s.Display == "table" {
				if b, ok := ec.taskRow(prefix, r, cols, task); ok {
					add(b, r.EntityType)
					continue
				}
			}
			add(ec.tableRow(prefix, r, cols), r.EntityType)
		}
	}
	// A nested section is a tree of group@1 (vocabulary 2): a part per
	// top-level node and per node with children, holding the node's row
	// and then its children. count is the node's items the user may see,
	// also those rela cut; a deeper node starts closed.
	var parts []halyard.Markup
	var walk func(nodes []v1.ViewTreeNode, parent string, depth int)
	walk = func(nodes []v1.ViewTreeNode, parent string, depth int) {
		for _, n := range nodes {
			start := len(blocks)
			add(ec.entityRow(prefix, n.Entity, showType), n.Entity.Type)
			if len(blocks) == start {
				continue
			}
			if depth > 0 && len(n.Children) == 0 && !n.HasMoreChildren {
				continue
			}
			id := "n:" + blocks[start].ID
			mi := len(parts)
			parts = append(parts, halyard.Markup{ID: id, Kind: vocab.TypeGroupV1, Label: blocks[start].Label, Parent: parent})
			walk(n.Children, id, depth+1)
			shown := int64(len(blocks) - start)
			count := shown
			switch {
			case n.ChildCount > len(n.Children):
				count += int64(n.ChildCount - len(n.Children))
			case n.HasMoreChildren:
				count = -1
			}
			parts[mi].Start, parts[mi].End = blocks[start].ID, blocks[len(blocks)-1].ID
			parts[mi].Props = vocab.GroupV1{Collapsed: depth > 0, Count: count}.Encode()
		}
	}
	var groups []halyard.Markup
	if len(s.Groups) > 0 {
		for gi, g := range s.Groups {
			start := len(blocks)
			addEntities(g.Entities)
			cols := g.Columns
			if len(cols) == 0 {
				cols = s.Columns
			}
			addRows(g.Rows, cols)
			if len(blocks) == start {
				continue
			}
			groups = append(groups, halyard.Markup{
				ID: "g:" + ec.sectionKey(i) + ":" + strconv.Itoa(gi), Kind: vocab.TypeGroupV1, Label: g.GroupName,
				Start: blocks[start].ID, End: blocks[len(blocks)-1].ID,
				Props: vocab.GroupV1{Count: int64(len(blocks) - start)}.Encode(),
			})
		}
		return blocks, groups
	}
	addEntities(s.Entities)
	addRows(s.Rows, s.Columns)
	walk(s.Tree, "", 0)
	return blocks, parts
}

// entityRow is a related entity of a cards or list section as record@1.
func (ec *entityCtx) entityRow(prefix string, e v1.ViewEntity, showType bool) halyard.Block {
	r := rec{Key: e.ID, Fields: []baseline.Field{}}
	def := ec.schema.Entities[e.Type]
	vals := newValuesIn(ec.schema, ec.in)
	var lk FieldLook
	if len(e.Fields) > 0 {
		for _, f := range e.Fields {
			bf := withRaw(ec.in.Lang, baseline.Field{Label: f.Label, Value: ec.shownValues(e.Type, f.Property, f.Values)},
				def.Properties[f.Property].Type, f.Values)
			// The linked record already names itself in the inspector.
			if ec.in.Target.Query.Get(panelParam) == "1" && f.Property == def.Primary && bf.Value == e.Title {
				continue
			}
			if f.Property != "" && !slices.ContainsFunc(r.Fields, func(o baseline.Field) bool { return o.Field == f.Property }) {
				bf.Field = f.Property
				vals.Decorate(e.Type, f.Property, rawOr(e.Props[f.Property], f.Values), &lk)
			}
			r.Fields = append(r.Fields, bf)
		}
	} else {
		for _, name := range slices.Sorted(maps.Keys(e.Props)) {
			if name == def.Primary {
				continue
			}
			prop := def.Properties[name]
			r.Fields = append(r.Fields, baseline.Field{Field: name, Label: propLabel(prop, name),
				Value: displayValue(ec.in.Lang, ec.schema, prop, e.Props[name])})
			vals.Decorate(e.Type, name, e.Props[name], &lk)
		}
	}
	r.look(lk)
	r.Thumb = vals.Thumb(e.Type, def.Plural, e.ID, e.Props)
	if showType {
		r.field("_kind", T(ec.in, "Kind"), labelOfType(ec.schema, e.Type))
	}
	r.Tone = ec.statusTone(e.Type, e.Props)
	return r.block(prefix+e.ID, recordTitle(ec.in, e.Title, e.ID))
}

// rawOr is the raw value v, or the first of the shown values when rela
// sent no raw value, for a color lookup.
func rawOr(v any, shown []string) any {
	if v == nil && len(shown) > 0 {
		return shown[0]
	}
	return v
}

// tableRow is a related entity of a table section as record@1, one field per
// column.
func (ec *entityCtx) tableRow(prefix string, row v1.ViewRow, cols []v1.ViewColumn) halyard.Block {
	r := rec{Key: row.EntityID, Fields: []baseline.Field{}}
	vals := newValuesIn(ec.schema, ec.in)
	var lk FieldLook
	label := ""
	for ci, c := range row.Cells {
		name := T(ec.in, "Value")
		if ci < len(cols) {
			name = cols[ci].Label
			if name == "" && cols[ci].Property != "" {
				name = propLabel(ec.schema.Entities[row.EntityType].Properties[cols[ci].Property], cols[ci].Property)
			}
			if name == "" {
				name = humanize(cols[ci].Relation)
			}
		}
		val := strings.Join(c.Values, ", ")
		if ci < len(cols) && cols[ci].Relation == "" {
			val = ec.shownValues(row.EntityType, cols[ci].Property, c.Values)
		}
		if ci == 0 && label == "" {
			label = val
			if label != "" && ec.in.Target.Query.Get(panelParam) == "1" && ci < len(cols) && cols[ci].Property != "" && cols[ci].Property == ec.schema.Entities[row.EntityType].Primary {
				continue
			}
		}
		bf := baseline.Field{Label: name, Value: val}
		if ci < len(cols) && cols[ci].Relation == "" {
			bf = withRaw(ec.in.Lang, bf, ec.schema.Entities[row.EntityType].Properties[cols[ci].Property].Type, c.Values)
		}
		if ci < len(cols) && cols[ci].Property != "" && cols[ci].Relation == "" &&
			!slices.ContainsFunc(r.Fields, func(o baseline.Field) bool { return o.Field == cols[ci].Property }) {

			prop := cols[ci].Property
			bf.Field = prop
			vals.Decorate(row.EntityType, prop, rawOr(row.Props[prop], c.Values), &lk)
		}
		r.Fields = append(r.Fields, bf)
	}
	label = recordTitle(ec.in, label, row.EntityID)
	r.look(lk)
	r.Thumb = vals.Thumb(row.EntityType, ec.schema.Entities[row.EntityType].Plural, row.EntityID, row.Props)
	r.Tone = ec.statusTone(row.EntityType, row.Props)
	return r.block(prefix+row.EntityID, label)
}

// shownValues joins the values rela shows for property name of type typ,
// with enum values as their labels and dates in the reader's language.
func (ec *entityCtx) shownValues(typ, name string, values []string) string {
	prop := ec.schema.Entities[typ].Properties[name]
	return displayValue(ec.in.Lang, ec.schema, prop, values)
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func labelOfType(schema *v1.Schema, t string) string {
	if d, ok := schema.Entities[t]; ok && d.Label != "" {
		return d.Label
	}
	return humanize(t)
}

// statusTone is the tone of a row from its status property, when the
// config styles the value and the style means a state (Values.Tone).
func (ec *entityCtx) statusTone(typ string, props map[string]any) string {
	if _, ok := ec.schema.Entities[typ]; !ok || ec.in.Config == nil {
		return ""
	}
	if _, ok := props["status"].(string); !ok {
		return ""
	}
	return newValuesIn(ec.schema, ec.in).Tone(typ, "status", props["status"])
}

// layout lays the sections out on the page, stacked as in the SPA: their
// blocks in order, one section@1 per section with a heading. A section
// without a label (the unheaded properties) has no markup. Labels are made
// unique, since an outgoing and an incoming relation may share a heading.
func (pb *pageBuild) layout() {
	seen := map[string]int{}
	for _, t := range pb.tabs {
		if len(t.blocks) == 0 {
			continue
		}
		pb.page.Blocks = append(pb.page.Blocks, t.blocks...)
		if t.label == "" {
			pb.page.Markup = append(pb.page.Markup, slices.Concat(t.groups, t.forms)...)
			continue
		}
		label := t.label
		if seen[t.label]++; seen[t.label] > 1 {
			label += " (" + strconv.Itoa(seen[t.label]) + ")"
		}
		m := halyard.Markup{ID: t.id, Kind: baseline.TypeSectionV1, Label: label,
			Start: t.blocks[0].ID, End: t.blocks[len(t.blocks)-1].ID}
		if t.collapsed {
			m.Kind = vocab.TypeGroupV1
			m.Props = vocab.GroupV1{Count: t.count, Collapsed: true}.Encode()
		} else if t.relationList != "" {
			m.Kind = vocab.TypeGroupV1
			m.Props = vocab.GroupV1{Count: -1}.Encode()
			m.Props["relationList"] = t.relationList
		}
		pb.page.Markup = append(pb.page.Markup, m)
		for _, g := range slices.Concat(t.groups, t.forms) {
			if g.Parent == "" {
				g.Parent = t.id
			}
			pb.page.Markup = append(pb.page.Markup, g)
		}
	}
}

// rowClasses lists the classes of the related rows on the page: "t:<type>"
// for a row, "u:<type>" for a row that can be unlinked.
func (ec *entityCtx) rowClasses(pb *pageBuild) []string {
	var out []string
	for c := range pb.page.Classes {
		if strings.HasPrefix(c, "t:") || strings.HasPrefix(c, "u:") {
			out = append(out, c)
		}
	}
	slices.Sort(out)
	return out
}

// fieldActions adds one field action per editable property.
func (ec *entityCtx) fieldActions(pb *pageBuild) {
	for _, name := range slices.Sorted(maps.Keys(pb.fields)) {
		f := pb.fields[name]
		in, ok := ec.fieldInputOf(name, f.prop, "")
		if !ok {
			continue
		}
		if f.kind == kindLongText {
			in.Type = "longtext"
		}
		a := halyard.Action{
			ID: "set:" + name, Label: Tf(ec.in, "Set %s", propLabel(f.prop, name)),
			Scope:   halyard.Scope{Level: halyard.LevelField, Field: name},
			Touches: []string{name}, Optimistic: "set", Kind: halyard.KindSubmit,
		}
		// Only a literal primary title can safely be edited as the heading.
		if ec.libraryPanel && name == ec.def.Primary && f.kind == kindText && ec.e.Properties[name] == ec.title() {
			pb.page.Actions = append(pb.page.Actions, inlineForm(a, vocab.Edit{Input: "text"}, in))
		} else {
			pb.page.Actions = append(pb.page.Actions, editForm(a, in))
		}
	}
}

// errBadValue is the refusal of a value that does not fit its input.
func errBadValue(l Lang, subject, name string, err error) *halyard.Outcome {
	return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/" + name, Subject: subject,
		Detail: Tf(l, "The value is not valid: %v.", err)})
}

// mentionedBy follows rela's cursor even on a short or empty page. The
// server suppresses this panel when a configured traversal replaces it.
func (ec *entityCtx) mentionedBy(ctx context.Context, pb *pageBuild) {
	t := ec.in.Target
	if ec.view == nil || ec.view.HideMentionedByPanel || t.Read.AsOf != "" {
		return
	}
	cursor := t.Query.Get("mentions_after")
	q := url.Values{}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	res, err := getJSON[v1.MentionedByResponse](ctx, ec.in.API, viewAPIPath(q, t.Read, ec.plural, ec.addr, "mentioned-by"))
	if err != nil {
		return
	}
	tab := tabBuild{id: "tab:backlinks", label: T(ctx, "Mentioned by")}
	for i, m := range res.Items {
		id := "backlink:" + strconv.Itoa(i)
		addr := viewAddress(m.ID, m.Face)
		r := rec{}
		if !ec.view.HideMentionedByID && m.Title != "" && m.Title != m.ID {
			r.Key = addr
		}
		tab.blocks = append(tab.blocks, r.block(id, recordTitle(ec.in, m.Title, m.ID)))
		if !m.Inaccessible && m.Type != "" {
			pb.page.Actions = append(pb.page.Actions, navAction("open:"+id, T(ctx, "Open"), id, viewPath(t, nil, "entity", m.Type, addr)))
		}
	}
	if res.Truncated {
		tab.blocks = append(tab.blocks, noteBlock("backlink:partial", T(ctx, "Some mentions may be missing.")))
	}
	link := func(id, label, next string) {
		q := cloneQuery(t.Query)
		q.Del("mentions_after")
		if next != "" {
			q.Set("mentions_after", next)
		}
		tab.blocks = append(tab.blocks, noteBlock(id, label))
		pb.page.Actions = append(pb.page.Actions, navAction(id, label, id, viewPath(t, q, "entity", ec.typ, ec.addr)))
	}
	if cursor != "" {
		link("backlink:first", T(ctx, "First mentions"), "")
	}
	if res.NextCursor != "" {
		link("backlink:more", T(ctx, "More mentions"), res.NextCursor)
	}
	if len(tab.blocks) > 0 {
		pb.tabs = append(pb.tabs, tab)
	}
}
