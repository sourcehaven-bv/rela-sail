package pages

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
)

func shortDate(l Lang, d, today time.Time) string {
	text := fmtDate(l, d)
	if d.Year() == today.Year() {
		return strings.TrimSuffix(strings.TrimSuffix(text, " "+strconv.Itoa(d.Year())), ",")
	}
	return text
}

// Build the compact row only from the cells that rela returned. Leave a
// mismatched table alone, including any title or status the reader lacks.
func (ec *entityCtx) taskRow(prefix string, row v1.ViewRow, cols []v1.ViewColumn, t sailconf.TaskSection) (halyard.Block, bool) {
	var title, status, date, person string
	for i, col := range cols {
		if i >= len(row.Cells) {
			return halyard.Block{}, false
		}
		v := strings.Join(row.Cells[i].Values, ", ")
		switch {
		case col.Property == t.Status && col.Relation == "":
			status = v
		case t.Date != "" && col.Property == t.Date:
			date = v
		case t.Person != "" && col.Relation == t.Person:
			person = v
		case title == "":
			title = v
		}
	}
	if title == "" || status == "" {
		return halyard.Block{}, false
	}
	r := rec{Key: row.EntityID}
	r.field("_status", propLabel(ec.schema.Entities[row.EntityType].Properties[t.Status], t.Status), ec.shownValues(row.EntityType, t.Status, []string{status}))
	today := viewToday()
	due, ok := calendarDay(date, today.Location(), true)
	if ok {
		date = shortDate(ec.in.Lang, due, today)
	}
	r.field("_due", T(ec.in, "Due date"), date)
	r.field("_person", humanize(t.Person), person)
	if slices.Contains(t.Done, status) {
		r.Tone = vocab.ToneSuccess
		r.Icon = "done"
	} else if ok && due.Before(today) {
		r.Tone = vocab.ToneDanger
	}
	return r.block(prefix+row.EntityID, title), true
}

func ownTargets(c v1.ViewSectionCreate, typ string) v1.ViewSectionCreate {
	c.Targets = slices.DeleteFunc(slices.Clone(c.Targets), func(t v1.ViewSectionCreateTarget) bool { return t.EntityType != typ })
	return c
}

func (ec *entityCtx) taskOffers() []v1.ViewSectionCreate {
	offers := slices.Clone(ec.view.Create)
	for _, s := range ec.view.Sections {
		if s.Display != "table" || s.Create == nil || !ec.in.Sail.Style(ec.typ).TaskSections[s.Source].AddOwnType {
			continue
		}
		for i, c := range offers {
			if c.Relation == s.Create.Relation && c.LinkAs == s.Create.LinkAs {
				offers[i] = ownTargets(c, ec.typ)
			}
		}
	}
	return offers
}

func (ec *entityCtx) taskCreate(pb *pageBuild, side *v1.SidebarResponse) {
	for i, s := range ec.view.Sections {
		t, ok := ec.in.Sail.Style(ec.typ).TaskSections[s.Source]
		if !ok || s.Display != "table" || s.Create == nil || s.Heading == "" {
			continue
		}
		c := *s.Create
		if t.AddOwnType {
			c = ownTargets(c, ec.typ)
		}
		actions := contextCreateActions(ec.in, ec.schema, side, []v1.ViewSectionCreate{c}, ec.typ, ec.addr)
		for _, a := range actions {
			id := "tab:" + ec.sectionKey(i)
			a.ID = id + ":" + a.ID
			a.Scope = halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: id}}
			label := orStr(t.AddLabel, T(ec.in, "Add"))
			if len(actions) == 1 {
				a.Label = label
				a.Props = halyard.Props{"icon": "plus"}
			} else {
				a.Props = halyard.Props{"menu": label}
			}
			pb.page.Actions = append(pb.page.Actions, a)
		}
	}
}

const (
	completeLinked = "linked:complete"
	reopenLinked   = "linked:reopen"
)

type linkedToggle struct {
	action, plural, addr, field, current, next string
}

// A done category may include cancellation. Only the specifically configured
// completion value can be reopened from the checklist.
func (ec *entityCtx) linkedActions(pb *pageBuild, s v1.ViewSection, blocks []halyard.Block) {
	t := ec.in.Sail.Style(ec.typ).TaskSections[s.Source]
	if ec.past || s.Display != "table" || t.Complete == "" || t.Reopen == "" || len(s.Rows) != len(blocks) || len(s.Rows) > 100 || !slices.ContainsFunc(s.Columns, func(c v1.ViewColumn) bool { return c.Property == t.Status && c.Render == "input" }) {
		return
	}
	for i, row := range s.Rows {
		b := &blocks[i]
		current, ok := row.Props[t.Status].(string)
		if !ok || current == "" || row.FieldAffordances == nil || b.Class == "" {
			continue
		}
		role, action, label, next := "complete", completeLinked, "Mark complete", t.Complete
		if current == t.Complete {
			role, action, label, next = "reopen", reopenLinked, "Reopen", t.Reopen
		} else if slices.Contains(t.Done, current) {
			continue
		}
		field := (*row.FieldAffordances)[t.Status]
		allowed, limited := field.Options[next]
		if field.Writable != nil && !*field.Writable || limited && !allowed {
			continue
		}
		if !pb.hasAction(action) {
			pb.page.Actions = append(pb.page.Actions, halyard.Action{ID: action, Props: halyard.Props{"relationRole": role}, Kind: halyard.KindSubmit, Label: T(ec.in, label), Scope: halyard.Scope{Level: halyard.LevelBlock}})
		}
		cls := pb.page.Classes[b.Class]
		cls.Actions = append(slices.Clone(cls.Actions), action)
		b.Class += ":" + action
		pb.page.Classes[b.Class] = cls
		if pb.toggles == nil {
			pb.toggles = map[string]linkedToggle{}
		}
		pb.toggles[b.ID] = linkedToggle{action: action, plural: ec.schema.Entities[row.EntityType].Plural, addr: viewEntityRef(v1.Entity{ID: row.EntityID, Self: row.Self}), field: t.Status, current: current, next: next}
	}
}

// View rows lack version tokens. Verify the displayed state against the
// resolved face, then make the property write conditional on that read.
func (t linkedToggle) apply(ctx context.Context, in Input, s *halyard.Submit) (*halyard.Outcome, error) {
	e, err := readEntity(ctx, in.API, t.plural, t.addr, in.Target.Read)
	if err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	if !writable(e, t.field) {
		return Refused(halyard.Problem{Code: halyard.CodeForbidden, Subject: s.Subject, Detail: T(ctx, "This action is not available.")}), nil
	}
	if e.Properties[t.field] != t.current || e.Versions == nil || e.Versions.Properties[t.field] == "" {
		return Refused(halyard.Problem{Code: halyard.CodeStale, Subject: s.Subject, Detail: T(ctx, "Reload the page and try again.")}), nil
	}
	copy := *s
	copy.Preconditions = map[string]string{t.field: e.Versions.Properties[t.field]}
	return patchField(ctx, in.API, t.plural, e, t.field, t.next, &copy, in.Target.Read.World)
}
