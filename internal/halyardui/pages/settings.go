package pages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

// Look is the shared look of the UI: the palette, the create-form defaults
// and the logo. rela serves it through uihost.Host.Look and Host.Edit, not
// through /api/v1, so the settings page reaches it through a Backend that
// also implements [LookBackend]. Every save checks settings:edit for the
// principal on the context itself.
type Look struct {
	Reads  uihost.AppearanceReads
	Writes uihost.AppearanceWrites
}

// LookBackend is a Backend that reaches the shared look.
type LookBackend interface {
	Backend
	Look() Look
}

type lookBackend struct {
	Backend
	look Look
}

func (l lookBackend) Look() Look { return l.look }

// DoMultipart forwards to the wrapped backend, so wrapping for the look
// keeps uploads working (see [multipartAPI]).
func (l lookBackend) DoMultipart(ctx context.Context, method, path, field, filename string, data []byte, out any) error {
	m, ok := l.Backend.(multipartAPI)
	if !ok {
		return errors.New("pages: the backend cannot send multipart requests")
	}
	return m.DoMultipart(ctx, method, path, field, filename, data, out)
}

// WithLook returns be with the shared look, for [New]. Without it the
// settings page is not found.
func WithLook(be Backend, reads uihost.AppearanceReads, writes uihost.AppearanceWrites) Backend {
	return lookBackend{Backend: be, look: Look{Reads: reads, Writes: writes}}
}

// settingsColors are the palette roles in the SPA's order.
var settingsColors = []string{"base", "surface", "accent", "text", "success", "error", "warning", "info"}

// settingsColor reads a light or dark color of role from c.
func settingsColor(c *uiconf.PaletteConfig, dark bool, role string) string {
	pc := c.PaletteColors
	if dark {
		if c.Dark.Explicit == nil {
			return ""
		}
		pc = c.Dark.Explicit.PaletteColors
	}
	return map[string]string{
		"base": pc.Base, "surface": pc.Surface, "accent": pc.Accent, "text": pc.Text,
		"success": pc.Success, "error": pc.Error, "warning": pc.Warning, "info": pc.Info,
	}[role]
}

// settingsPalette is the palette the form values describe, keeping the
// stored badges and named colors. It goes through the palette's JSON
// form, which the SPA's save sends too.
func settingsPalette(stored uiconf.PaletteConfig, s *halyard.Submit) (*uiconf.PaletteConfig, error) {
	b, err := json.Marshal(stored)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if uerr := json.Unmarshal(b, &m); uerr != nil {
		return nil, uerr
	}
	dark := map[string]any{}
	if old, ok := m["dark"].(map[string]any); ok {
		dark = old
	}
	for _, role := range settingsColors {
		v := admValue(s, "light:"+role)
		m[role] = v
		d := admValue(s, "dark:"+role)
		dark[role] = d
	}
	if split, _ := s.Values["split"].(bool); split {
		m["dark"] = dark
	} else {
		m["dark"] = false
	}
	b, err = json.Marshal(m)
	if err != nil {
		return nil, err
	}
	var out uiconf.PaletteConfig
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("%w: %w", uihost.ErrInvalidPalette, err)
	}
	return &out, nil
}

// settingsBlock is the id of the settings page's header block.
const settingsBlock = "settings"

// buildSettings is the settings page. A user with settings:edit gets the
// shared defaults, palette and logo with their actions; everyone gets the
// application info. It is not live, as in the SPA.
func buildSettings(ctx context.Context, in Input) (Built, error) {
	lb, ok := in.API.(LookBackend)
	if !ok {
		return Built{}, server.ErrNotFound
	}
	look := lb.Look()
	canEdit := look.Writes.PermitsEdit != nil && look.Writes.PermitsEdit(ctx)
	ss := &settingsPage{in: in, look: look}
	p := &halyard.Page{Title: T(ctx, "Settings"), Lens: vocab.TypeItemV1, Subject: settingsBlock, Props: vocab.ItemV1{}.Encode()}
	h := rec{}
	if canEdit {
		h.Text = T(ctx, "Configure default values for new entities")
		h.Fields = []baseline.Field{admField(T(ctx, "File"), ".rela/user-defaults.yaml")}
	}
	p.Blocks = append(p.Blocks, admHeader(settingsBlock, T(ctx, "Settings"), h))
	if canEdit {
		schema, err := in.Reads.Schema(ctx)
		if err != nil {
			return Built{}, ReadError(err)
		}
		ss.schema = schema
		ss.defaults(p)
		ss.palette(p)
		ss.logo(p)
	}
	ss.appInfo(p)
	return Built{Page: p, Submit: ss.submit}, nil
}

type settingsPage struct {
	in     Input
	look   Look
	schema *v1.Schema
	ud     uiconf.UserDefaults
	pal    uiconf.PaletteConfig
	// removes maps a remove action to what it removes.
	removes map[string]func(*uiconf.UserDefaults)
}

// propChoices are the properties of every entity type, merged by name.
func (ss *settingsPage) propChoices() []choice {
	names := map[string]bool{}
	for _, et := range ss.schema.Entities {
		for n := range et.Properties {
			names[n] = true
		}
	}
	var out []choice
	for _, n := range slices.Sorted(maps.Keys(names)) {
		out = append(out, choice{Value: n, Label: n})
	}
	return out
}

func (ss *settingsPage) relChoices() []choice {
	var out []choice
	for _, n := range slices.Sorted(maps.Keys(ss.schema.Relations)) {
		out = append(out, choice{Value: n, Label: admOr(ss.schema.Relations[n].Label, n)})
	}
	return out
}

func (ss *settingsPage) typeChoices() []choice {
	var out []choice
	for _, n := range slices.Sorted(maps.Keys(ss.schema.Entities)) {
		out = append(out, choice{Value: n, Label: admOr(ss.schema.Entities[n].Label, n)})
	}
	return out
}

// settingsCard closes a settings section: a group@1 over the blocks from
// first, drawn on a card surface (surface@1) as the SPA draws each section.
// Its controls are markup actions on the part.
func settingsCard(p *halyard.Page, first int, id, label string) {
	admGroup(p, first, id, vocab.TypeGroupV1, label, nil)
	m := &p.Markup[len(p.Markup)-1]
	m.Decor = append(m.Decor, halyard.Decoration{Name: vocab.TypeSurfaceV1,
		Props: vocab.SurfaceV1{Variant: vocab.SurfaceV1VariantCard, Inset: vocab.SurfaceV1InsetMd, Tone: vocab.SurfaceV1ToneNeutral}.Encode()})
}

func settingsPart(id string) halyard.Scope {
	return halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: id}}
}

func (ss *settingsPage) defaults(p *halyard.Page) {
	if ss.look.Reads.UserDefaults != nil {
		if ud := ss.look.Reads.UserDefaults(); ud != nil {
			ss.ud = *ud
		}
	}
	ss.removes = map[string]func(*uiconf.UserDefaults){}
	remove := func(id, label string, f func(*uiconf.UserDefaults)) {
		aid := "remove:" + id
		p.Actions = append(p.Actions, admBlockSubmit(aid, label, id, nil))
		admAllow(p, &p.Blocks[len(p.Blocks)-1], aid)
		ss.removes[aid] = f
	}
	// Property defaults.
	first := len(p.Blocks)
	p.Blocks = append(p.Blocks, noteBlock("desc:props", T(ss.in, "Default values applied when creating any entity type.")))
	for _, n := range slices.Sorted(maps.Keys(ss.ud.Defaults)) {
		p.Blocks = append(p.Blocks, admRow("prop:"+n, n, rec{Fields: []baseline.Field{admField(T(ss.in, "Value"), ss.ud.Defaults[n])}}))
		remove("prop:"+n, T(ss.in, "Remove"), func(ud *uiconf.UserDefaults) { delete(ud.Defaults, n) })
	}
	settingsCard(p, first, "p:props", T(ss.in, "Property Defaults"))
	p.Actions = append(p.Actions, withForm(halyard.Action{ID: "set:prop", Label: T(ss.in, "Add property default"), Kind: halyard.KindSubmit,
		Scope: settingsPart("p:props")},
		formInput{Name: "property", Label: T(ss.in, "Property"), Type: "choice", Required: true, Choices: ss.propChoices()},
		formInput{Name: "value", Label: T(ss.in, "Value"), Type: "text"},
	))
	// Relation defaults.
	first = len(p.Blocks)
	p.Blocks = append(p.Blocks, noteBlock("desc:rels", T(ss.in, "Default relations created when making a new entity.")))
	for _, n := range slices.Sorted(maps.Keys(ss.ud.RelationDefaults)) {
		p.Blocks = append(p.Blocks, admRow("rel:"+n, n, rec{Fields: []baseline.Field{admField(T(ss.in, "Target"), ss.ud.RelationDefaults[n])}}))
		remove("rel:"+n, T(ss.in, "Remove"), func(ud *uiconf.UserDefaults) { delete(ud.RelationDefaults, n) })
	}
	settingsCard(p, first, "p:rels", T(ss.in, "Relation Defaults"))
	p.Actions = append(p.Actions, withForm(halyard.Action{ID: "set:rel", Label: T(ss.in, "Add relation default"), Kind: halyard.KindSubmit,
		Scope: settingsPart("p:rels")},
		formInput{Name: "relation", Label: T(ss.in, "Relation"), Type: "choice", Required: true, Choices: ss.relChoices()},
		formInput{Name: "target", Label: T(ss.in, "Target id"), Type: "text", Required: true},
	))
	// Overrides.
	first = len(p.Blocks)
	p.Blocks = append(p.Blocks, noteBlock("desc:over", T(ss.in, "Override defaults for specific entity types. First matching override takes precedence.")))
	for i, o := range ss.ud.Overrides {
		id := "over:" + strconv.Itoa(i)
		var fields []baseline.Field
		for _, n := range slices.Sorted(maps.Keys(o.Defaults)) {
			fields = append(fields, admField(n, o.Defaults[n]))
		}
		for _, n := range slices.Sorted(maps.Keys(o.RelationDefaults)) {
			fields = append(fields, admField(n, o.RelationDefaults[n]))
		}
		p.Blocks = append(p.Blocks, admRow(id, strings.Join(o.Types, ", "), rec{Fields: fields}))
		remove(id, T(ss.in, "Remove override group"), func(ud *uiconf.UserDefaults) {
			if i < len(ud.Overrides) {
				ud.Overrides = slices.Delete(ud.Overrides, i, i+1)
			}
		})
	}
	settingsCard(p, first, "p:over", T(ss.in, "Overrides"))
	p.Actions = append(p.Actions, withForm(halyard.Action{ID: "add:over", Label: T(ss.in, "Add override group"), Kind: halyard.KindSubmit,
		Scope: settingsPart("p:over")},
		formInput{Name: "types", Label: T(ss.in, "Entity Types"), Type: "multichoice", Required: true, Choices: ss.typeChoices()},
		formInput{Name: "property", Label: T(ss.in, "Property"), Type: "choice", Choices: append([]choice{{}}, ss.propChoices()...)},
		formInput{Name: "value", Label: T(ss.in, "Property value"), Type: "text"},
		formInput{Name: "relation", Label: T(ss.in, "Relation"), Type: "choice", Choices: append([]choice{{}}, ss.relChoices()...)},
		formInput{Name: "target", Label: T(ss.in, "Relation target id"), Type: "text"},
	))
}

func (ss *settingsPage) palette(p *halyard.Page) {
	if ss.look.Reads.UserPalette != nil {
		if pal := ss.look.Reads.UserPalette(); pal != nil {
			ss.pal = *pal
		}
	}
	pal := ss.pal
	split := !pal.Dark.Disabled
	first := len(p.Blocks)
	p.Blocks = append(p.Blocks, noteBlock("desc:palette",
		T(ss.in, "Customize the color palette. Empty fields use built-in defaults. File: .rela/palette.yaml")))
	form := []formInput{{Name: "split", Label: T(ss.in, "Light + Dark"), Type: "boolean", Value: split}}
	var dark []formInput
	for _, role := range settingsColors {
		light := settingsColor(&pal, false, role)
		fields := []baseline.Field{admField(T(ss.in, "Light"), admOr(light, T(ss.in, "default")))}
		d := settingsColor(&pal, true, role)
		if split {
			fields = append(fields, admField(T(ss.in, "Dark"), admOr(d, T(ss.in, "inherits"))))
		}
		p.Blocks = append(p.Blocks, admRow("color:"+role, role, rec{Fields: fields}))
		// A colour input (vocabulary 18). No #rrggbb pattern: rela also
		// takes #rgb and #rrggbbaa, and checks every value on save.
		form = append(form, formInput{Name: "light:" + role, Label: role, Type: vocab.InputColor, Value: light})
		dark = append(dark, formInput{Name: "dark:" + role, Label: Tf(ss.in, "%s (dark)", role), Type: vocab.InputColor, Value: d})
	}
	for _, n := range slices.Sorted(maps.Keys(pal.Badges)) {
		p.Blocks = append(p.Blocks, admRow("badge:"+n, n, rec{Key: "badge",
			Fields: []baseline.Field{admField(T(ss.in, "Light"), pal.Badges[n])}}))
	}
	settingsCard(p, first, "p:palette", T(ss.in, "Appearance"))
	p.Actions = append(p.Actions,
		editForm(halyard.Action{ID: "palette", Label: T(ss.in, "Edit palette"), Weight: "main", Kind: halyard.KindSubmit,
			Scope: settingsPart("p:palette")}, append(form, dark...)...),
		halyard.Action{ID: "palette:reset", Label: T(ss.in, "Reset"), Weight: "danger", Kind: halyard.KindSubmit,
			Scope: settingsPart("p:palette"), Help: T(ss.in, "Use the built-in palette again."),
			Confirm: T(ss.in, "Reset the palette?")})
}

func (ss *settingsPage) logo(p *halyard.Page) {
	set := false
	if ss.look.Reads.LogoURL != nil {
		set = ss.look.Reads.LogoURL() != nil
	}
	first := len(p.Blocks)
	text := T(ss.in, "No logo set")
	if set {
		text = T(ss.in, "A logo is set.")
	}
	p.Blocks = append(p.Blocks, noteBlock("logo", text+" "+T(ss.in, "File: .rela/theme/logo")))
	settingsCard(p, first, "p:logo", T(ss.in, "Logo"))
	if set {
		p.Actions = append(p.Actions, halyard.Action{ID: "logo:remove", Label: T(ss.in, "Remove logo"), Weight: "danger",
			Confirm: T(ss.in, "Remove the logo?"), Kind: halyard.KindSubmit, Scope: settingsPart("p:logo")})
	}
}

func (ss *settingsPage) appInfo(p *halyard.Page) {
	if ss.in.Config == nil || (ss.in.Config.App.Name == "" && ss.in.Config.App.Description == "") {
		return
	}
	first := len(p.Blocks)
	app := ss.in.Config.App
	p.Blocks = append(p.Blocks, admRow("app", admOr(app.Name, "rela"), rec{Text: app.Description,
		Fields: []baseline.Field{admField(T(ss.in, "Name"), app.Name)}}))
	settingsCard(p, first, "p:app", T(ss.in, "Application Info"))
}

func (ss *settingsPage) submit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	w := ss.look.Writes
	var err error
	switch a.ID {
	case "palette":
		var pal *uiconf.PaletteConfig
		if pal, err = settingsPalette(ss.pal, s); err == nil {
			err = w.SavePalette(ctx, pal)
		}
	case "palette:reset":
		err = w.SavePalette(ctx, &uiconf.PaletteConfig{})
	case "logo:remove":
		err = w.DeleteLogo(ctx)
	default:
		ud, out := ss.editDefaults(a, s)
		if out != nil {
			return out, nil
		}
		err = w.SaveDefaults(ctx, ud)
	}
	if err != nil {
		return settingsOutcome(ss.in.Lang, s, err)
	}
	return &halyard.Outcome{Outcome: halyard.Stored}, nil
}

// editDefaults applies a defaults action to a copy of the stored defaults.
func (ss *settingsPage) editDefaults(a *halyard.Action, s *halyard.Submit) (*uiconf.UserDefaults, *halyard.Outcome) {
	ud := uiconf.UserDefaults{
		Defaults: maps.Clone(ss.ud.Defaults), RelationDefaults: maps.Clone(ss.ud.RelationDefaults),
		Overrides: slices.Clone(ss.ud.Overrides),
	}
	if ud.Defaults == nil {
		ud.Defaults = map[string]string{}
	}
	if ud.RelationDefaults == nil {
		ud.RelationDefaults = map[string]string{}
	}
	if f, ok := ss.removes[a.ID]; ok {
		f(&ud)
		return &ud, nil
	}
	switch a.ID {
	case "set:prop":
		n := admValue(s, "property")
		if n == "" {
			return nil, admInvalid(s, "property", T(ss.in, "Pick a property."))
		}
		v := admValue(s, "value")
		ud.Defaults[n] = v
	case "set:rel":
		n := admValue(s, "relation")
		t := admValue(s, "target")
		if n == "" || t == "" {
			return nil, admInvalid(s, "relation", T(ss.in, "Pick a relation and a target."))
		}
		ud.RelationDefaults[n] = t
	case "add:over":
		raw, _ := s.Values["types"].([]any)
		var types []string
		for _, x := range raw {
			if t, ok := x.(string); ok && t != "" {
				types = append(types, t)
			}
		}
		if len(types) == 0 {
			return nil, admInvalid(s, "types", T(ss.in, "Pick at least one entity type."))
		}
		o := uiconf.DefaultOverride{Types: types, Defaults: map[string]string{}, RelationDefaults: map[string]string{}}
		if n := admValue(s, "property"); n != "" {
			o.Defaults[n] = admValue(s, "value")
		}
		if n := admValue(s, "relation"); n != "" {
			o.RelationDefaults[n] = admValue(s, "target")
		}
		ud.Overrides = append(ud.Overrides, o)
	default:
		return nil, Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
			Detail: T(ss.in, "This action is not available.")})
	}
	return &ud, nil
}

// settingsOutcome maps the error of a save: no settings:edit is forbidden,
// a bad palette or logo invalid. Anything else is a fault of the server.
func settingsOutcome(l Lang, s *halyard.Submit, err error) (*halyard.Outcome, error) {
	switch {
	case errors.Is(err, uihost.ErrSettingsEditForbidden):
		return Refused(halyard.Problem{Code: halyard.CodeForbidden, Subject: s.Subject,
			Detail: Tf(l, "Saving the settings needs the %s permission.", uihost.PermSettingsEdit)}), nil
	case errors.Is(err, uihost.ErrInvalidPalette), errors.Is(err, uihost.ErrLogoTooLarge):
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Subject: s.Subject, Detail: err.Error()}), nil
	}
	return nil, err
}

type formAPI interface {
	DoForm(context.Context, string, string, map[string]string, []source.MultipartFile, any) error
}

// DoForm forwards a channel post with attachments through the look wrapper.
func (l lookBackend) DoForm(ctx context.Context, method, path string, fields map[string]string, files []source.MultipartFile, out any) error {
	m, ok := l.Backend.(formAPI)
	if !ok {
		return errors.New("pages: the backend cannot send multipart requests")
	}
	return m.DoForm(ctx, method, path, fields, files, out)
}
