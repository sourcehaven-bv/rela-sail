package pages

import (
	"cmp"
	"context"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// actionKeyPrefix marks a configured action in an entity's `_actions`.
const actionKeyPrefix = "action:"

// Deleting the principal's person can revoke the permission needed for
// Undo. Keep this destructive shortcut off both the detail and list pages.
func currentPerson(ctx context.Context, api API) *meResponse {
	me, _ := getJSON[meResponse](ctx, api, "/api/v1/_me")
	return me
}

func (me *meResponse) canOfferDelete(typ, id string) bool {
	// If the account lookup failed, wait for a successful read.
	return me != nil && (me.Person == nil || me.Person.Type != typ || me.Person.ID != id)
}

// toolbar adds the page actions of the entity page, in the SPA's order:
// commands, configured actions, copies, conversions, Edit, History-free
// extras, Export, Duplicate, Delete, then prev and next and help.
func (ec *entityCtx) toolbar(ctx context.Context, pb *pageBuild) {
	p := pb.page
	if !ec.past {
		if channels, err := getJSON[v1.ChannelList](ctx, ec.in.API, apiPath(nil, ec.plural, ec.writeAddr(), "_channels")); err == nil && len(channels.Types) > 0 {
			p.Actions = append(p.Actions, pageNav("channels", T(ctx, "Channels"), viewPath(ec.in.Target, nil, "entity", ec.typ, ec.writeAddr(), "channels")))
		}
		p.Actions = append(p.Actions, ec.commandActions(ctx)...)
		p.Actions = append(p.Actions, ec.configuredActions()...)
		p.Actions = append(p.Actions, ec.copyActions()...)
		p.Actions = append(p.Actions, ec.conversionActions()...)
		if to := ec.editTarget(); to != "" {
			p.Actions = append(p.Actions, halyard.Action{Kind: halyard.KindOpen, ID: "edit", Label: T(ctx, "Edit"), Key: "e", Weight: "main",
				Scope: halyard.Scope{Level: halyard.LevelPage}, To: to, Intent: "task"})
		}
	}
	side, sideErr := getJSON[v1.SidebarResponse](ctx, ec.in.API, sidebarPath(ec.in.Target.Space))
	if ec.in.Config != nil && ec.in.Config.App.HistoryEnabled && (sideErr != nil || side.HeaderButtons.History) {
		p.Actions = append(p.Actions, halyard.Action{Kind: halyard.KindOpen, ID: "history", Label: T(ctx, "History"), Key: "h",
			Scope: halyard.Scope{Level: halyard.LevelPage},
			To:    inSpace(ec.in.Target.Space, "/history/"+url.PathEscape(ec.typ)+"/"+url.PathEscape(ec.addr))})
	}
	if !ec.past {
		if sideErr != nil || (side.PilesAvailable && side.HeaderButtons.AddToPile) {
			p.Actions = append(p.Actions, ec.pileAction(ctx))
		}
		p.Actions = append(p.Actions, halyard.Action{Kind: halyard.KindOpen, ID: "duplicate", Label: T(ctx, "Duplicate"),
			Scope: halyard.Scope{Level: halyard.LevelPage}, To: ec.duplicateTarget(), Intent: "task"})
		if ec.e.Actions["delete"] && currentPerson(ctx, ec.in.API).canOfferDelete(ec.typ, ec.e.ID) {
			p.Actions = append(p.Actions, halyard.Action{ID: "delete", Label: T(ctx, "Delete"), Key: "Delete",
				Weight: "danger", Confirm: T(ctx, "Delete this item?"), Scope: halyard.Scope{Level: halyard.LevelPage}, Kind: halyard.KindSubmit})
		}
		p.Actions = append(p.Actions, contextCreateActions(ec.in, ec.schema, side, ec.taskOffers(), ec.typ, ec.addr)...)
		ec.taskCreate(pb, side)
	}
	p.Actions = append(p.Actions, ec.scopeActions(ctx)...)
	p.Actions = append(p.Actions, halyard.Action{Kind: halyard.KindOpen, ID: "help", Label: T(ctx, "Help"), Key: "?",
		Scope: halyard.Scope{Level: halyard.LevelPage}, To: inSpace(ec.in.Target.Space, "/help/"+url.PathEscape(ec.typ)), Intent: "task"})
}

// commandActions are the configured commands rela offers on this entity,
// in rela's order. A command runs as a job: the submit starts it and opens
// the job page, which follows its output live.
func (ec *entityCtx) commandActions(ctx context.Context) []halyard.Action {
	cmds := readCommands(ctx, ec.in.API, ec.typ)
	if len(cmds) == 0 {
		return nil
	}
	ec.commands = make(map[string]command, len(cmds))
	out := make([]halyard.Action, 0, len(cmds))
	for _, c := range cmds {
		if c.ID == "" {
			continue
		}
		ec.commands[c.ID] = c
		a := halyard.Action{ID: "cmd:" + c.ID, Label: cmp.Or(c.Label, humanize(c.ID)),
			Scope: halyard.Scope{Level: halyard.LevelPage}, Kind: halyard.KindSubmit}
		a.Confirm = c.Confirm
		out = append(out, a)
	}
	return out
}

// runCommand starts command id as a job and opens its page.
func (ec *entityCtx) runCommand(ctx context.Context, id string, s *halyard.Submit) (*halyard.Outcome, error) {
	c, ok := ec.commands[id]
	if !ok {
		return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
			Detail: T(ctx, "This command is not available.")}), nil
	}
	return startJob(ctx, ec.in.API, ec.in.Target.Space, c, ec.writeAddr(), s.Subject)
}

// configuredActions are the operator's actions rela offers on this entity
// (`action:<id>` in `_actions`), sorted by label.
func (ec *entityCtx) configuredActions() []halyard.Action {
	if ec.in.Config == nil {
		return nil
	}
	var out []halyard.Action
	for key, ok := range ec.e.Actions {
		id, isAction := strings.CutPrefix(key, actionKeyPrefix)
		if !ok || !isAction {
			continue
		}
		cfg, known := ec.in.Config.Actions[id]
		if !known {
			continue
		}
		a := halyard.Action{ID: "act:" + id, Label: cmp.Or(cfg.Label, humanize(id)), Help: cfg.Description,
			Scope: halyard.Scope{Level: halyard.LevelPage}, Kind: halyard.KindSubmit}
		if cfg.Confirm.Enabled {
			a.Confirm = cmp.Or(cfg.Confirm.Text, Tf(ec.in, "Run %s?", a.Label))
		}
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b halyard.Action) int {
		return cmp.Or(strings.Compare(a.Label, b.Label), strings.Compare(a.ID, b.ID))
	})
	return out
}

// editTarget is the path of the edit form: the configured edit form of the
// type, else the generated one. Empty when rela allows no update.
func (ec *entityCtx) editTarget() string {
	if !ec.e.Actions["update"] {
		return ""
	}
	if id := formOf(ec.in, ec.typ, "edit"); id != "" {
		return inSpace(ec.in.Target.Space, "/form/"+url.PathEscape(id)+"/"+url.PathEscape(ec.addr))
	}
	return inSpace(ec.in.Target.Space, "/edit/"+url.PathEscape(ec.typ)+"/"+url.PathEscape(ec.addr))
}

// duplicateTarget is the create form prefilled from this entity, with all
// its relations, which the user may drop (C-11).
func (ec *entityCtx) duplicateTarget() string {
	return inSpace(ec.in.Target.Space, createFormPath(ec.in, ec.typ)+"?"+url.Values{"copy": {ec.addr}}.Encode())
}

// createFormPath is the space-relative path of the create form of type
// typ: its configured create form, else the generated one.
func createFormPath(in Input, typ string) string {
	if id := formOf(in, typ, "create"); id != "" {
		return "/form/" + url.PathEscape(id)
	}
	return "/new/" + url.PathEscape(typ)
}

// contextCreateActions are the Create menu of a page about entity typ/addr:
// the types of the sections of its view that opted into `create:`, as rela
// offers them in creates, each to its form with the new entity linked to
// the entity.
func contextCreateActions(in Input, schema *v1.Schema, side *v1.SidebarResponse, creates []v1.ViewSectionCreate, typ, addr string) []halyard.Action {
	var out []halyard.Action
	seen := map[string]bool{}
	for _, c := range creates {
		incoming := c.LinkAs == "to" // the new entity is the target: incoming for it
		for _, t := range c.Targets {
			if in.Target.Space != "" && (side == nil || !slices.ContainsFunc(side.Create, func(o v1.SidebarCreate) bool { return o.Type == t.EntityType })) {
				continue
			}
			if t.EntityType == "" || seen[t.EntityType+"|"+t.FormID] {
				continue
			}
			seen[t.EntityType+"|"+t.FormID] = true
			to := createFormPath(in, t.EntityType)
			if t.FormID != "" {
				to = "/form/" + url.PathEscape(t.FormID)
			}
			q := url.Values{relPrefillKey: {relPrefill(schema, c.Relation, incoming, typ, addr)}}
			if t.Template != "" {
				q.Set("template", t.Template)
			}
			out = append(out, halyard.Action{Kind: halyard.KindOpen, ID: "create:" + t.EntityType + ":" + t.FormID,
				Label: cmp.Or(t.Label, labelOfType(schema, t.EntityType)),
				Scope: halyard.Scope{Level: halyard.LevelPage}, To: inSpace(in.Target.Space, to+"?"+q.Encode()),
				Intent: "task", Props: map[string]any{"menu": T(in, "Create")}})
		}
	}
	return out
}

// formOf is the id of the first configured form of type typ in mode
// ("edit" or "create"), in id order; "" for none. A form without a mode is
// a create form.
func formOf(in Input, typ, mode string) string {
	if in.Config == nil {
		return ""
	}
	for _, id := range slices.Sorted(maps.Keys(in.Config.Forms)) {
		f := in.Config.Forms[id]
		m := f.Mode
		if m == "" {
			m = "create"
		}
		if f.EntityType == typ && m == mode {
			return id
		}
	}
	return ""
}

// scopeActions are prev and next within the list the user came from, as
// the query of the page names it (see [entityScope]).
func (ec *entityCtx) scopeActions(ctx context.Context) []halyard.Action {
	scope, keep, ok := ec.entityScope()
	if !ok {
		return nil
	}
	pos := readPosition(ctx, ec.in.API, ec.addr, scope, ec.in.Target.Read.World)
	if pos == nil {
		return nil
	}
	var out []halyard.Action
	step := func(id, label, key string, ref *positionRef) {
		if ref == nil {
			return
		}
		addr := cmp.Or(ref.Address, ref.ID)
		out = append(out, halyard.Action{Kind: halyard.KindOpen, ID: id, Label: label, Key: key,
			Help:  positionText(pos),
			Scope: halyard.Scope{Level: halyard.LevelPage}, Intent: "replace",
			To: source.PathWith(EntityPath(ec.in, cmp.Or(ref.Type, ec.typ), addr), keep)})
	}
	step("prev", T(ctx, "Previous"), "p", pos.Prev)
	step("next", T(ctx, "Next"), "n", pos.Next)
	return out
}

func positionText(p *position) string {
	return strconv.Itoa(p.Current) + " of " + strconv.Itoa(p.Total)
}

// entityScope reads the list scope from the page query: `from` is a list
// id, `search` or `pile`; `q`, `sort`, `scope` and `pile` narrow it. keep
// is the query the prev and next paths carry on.
func (ec *entityCtx) entityScope() (scopeDescriptor, url.Values, bool) {
	q := ec.in.Target.Query
	from := q.Get("from")
	if from == "" {
		return scopeDescriptor{}, nil, false
	}
	keep := url.Values{}
	for _, k := range []string{"from", "q", "sort", "scope", "pile", "world"} {
		if v := q.Get(k); v != "" {
			keep.Set(k, v)
		}
	}
	s := scopeDescriptor{Sort: q.Get("sort"), Q: q.Get("q"), QueryScope: q.Get("scope")}
	switch from {
	case "search":
		s.Source = "search"
		if s.Q == "" {
			return scopeDescriptor{}, nil, false
		}
	case "pile":
		s = scopeDescriptor{Source: "pile", Pile: q.Get("pile")}
		if s.Pile == "" {
			return scopeDescriptor{}, nil, false
		}
	default:
		if ec.in.Config == nil {
			return scopeDescriptor{}, nil, false
		}
		l, ok := ec.in.Config.Lists[from]
		if !ok {
			return scopeDescriptor{}, nil, false
		}
		s.Source, s.Type, s.ListID = "list", l.EntityType, from
		// The rows the list showed: its static filters and query scope,
		// as the list read sends them.
		var static []staticFilter
		for _, f := range l.Filters {
			static = append(static, staticFilter(f))
		}
		s.Filters = staticParams(static)
		if s.QueryScope == "" {
			s.QueryScope = l.QueryScope
		}
	}
	return s, keep, true
}
