package pages

import (
	"slices"
	"strconv"
	"strings"
	"time"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"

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
