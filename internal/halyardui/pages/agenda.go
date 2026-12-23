package pages

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
)

// Resolve only spaces in this reader's switcher. A namespace, the active
// space and the places where creation is allowed are independent of this.
func primarySpaces(side *v1.SidebarResponse) map[string]v1.SidebarSpace {
	out := map[string]v1.SidebarSpace{}
	if side != nil {
		for _, sp := range side.Spaces {
			for _, typ := range sp.PrimaryFor {
				out[typ] = sp
			}
		}
	}
	return out
}

type agendaRow struct {
	block halyard.Block
	date  time.Time
}

// Keep card limits, filters, redaction and membership in the dashboard API.
// A scoped, mixed-format or validation dashboard keeps its original layout.
func (d *dashboardBuilder) agenda(ctx context.Context, res v1.DashboardResponse) bool {
	if d.in.Sail == nil || res.Validation {
		return false
	}
	a, ok := d.in.Sail.Agendas[d.name]
	if !ok {
		return false
	}
	for _, c := range res.Cards {
		if c.List == "" || c.Display != "table" || c.Scope != nil || c.Records != nil {
			return false
		}
	}
	d.primary = primarySpaces(d.side)
	// A single-space dashboard already supplies the context in its heading.
	mixed := false
	first := ""
	for _, c := range res.Cards {
		typ := d.in.Config.Lists[c.List].EntityType
		source := orStr(d.primary[typ].ID, "type:"+typ)
		if first == "" {
			first = source
		}
		if first != source {
			mixed = true
		}
	}
	type part struct {
		rows    []agendaRow
		notices []halyard.Block
		sub     dashboardBuilder
	}
	parts := make([]part, len(res.Cards))
	today := viewToday()
	var wg sync.WaitGroup
	for i, c := range res.Cards {
		wg.Go(func() {
			p := &parts[i]
			sub := &p.sub
			*sub = dashboardBuilder{in: d.in, schema: d.schema, name: d.name, classes: map[string]string{}}
			blocks, _, err := sub.listCard(ctx, c)
			if err != nil {
				p.notices = []halyard.Block{viewText("error:"+strconv.Itoa(c.Index), c.Title, T(ctx, "This card could not be loaded."))}
				return
			}
			if len(blocks) == 0 {
				return
			}
			contexts := sub.agendaContexts(ctx, c, a)
			typ := d.in.Config.Lists[c.List].EntityType
			for _, b := range blocks {
				if b.Type != vocab.TypeRecordV1 {
					p.notices = append(p.notices, b)
					continue
				}
				record, _, _ := vocab.DecodeRecordV1(b.Props)
				var day time.Time
				for _, f := range record.Fields {
					if f.Field == a.Date {
						day, _ = calendarDay(orStr(f.Raw, f.Value), today.Location(), true)
					}
				}
				r := rec{Key: record.Key}
				if mixed {
					sp := d.primary[typ]
					r.field("_source", T(ctx, "Space"), orStr(sp.ShortLabel, orStr(sp.Label, d.schema.Entities[typ].Label)))
				}
				contextRow := contexts[record.Key]
				r.Fields = append(r.Fields, contextRow.Fields...)
				r.FieldTags = contextRow.FieldTags
				if !day.IsZero() {
					value := fmtDate(d.in.Lang, day)
					switch {
					case day.Equal(today):
						value = T(ctx, "Today")
					case day.Equal(today.AddDate(0, 0, 1)):
						value = T(ctx, "Tomorrow")
					case day.Year() == today.Year():
						value = strings.TrimSuffix(strings.TrimSuffix(value, " "+strconv.Itoa(day.Year())), ",")
					}
					r.field("_due", T(ctx, "Due date"), value)
				}
				b.Props = r.props()
				p.rows = append(p.rows, agendaRow{b, day})
			}
		})
	}
	wg.Wait()
	var rows []agendaRow
	for _, p := range parts {
		rows = append(rows, p.rows...)
		for cls, typ := range p.sub.classes {
			d.classes[cls] = typ
		}
		for _, sub := range p.sub.live {
			d.watch(sub.Key, sub.Path)
		}
	}
	d.agendaGroups(rows, today)
	for i, p := range parts {
		if len(p.notices) > 0 {
			d.tile(fmt.Sprintf("notice:%d", i), res.Cards[i].Title, dashboardColumns, "", p.notices)
		}
	}
	if len(d.page.Blocks) == 0 {
		d.tile("agenda:empty", d.page.Title, dashboardColumns, "", nil)
	}
	return true
}

func (d *dashboardBuilder) agendaGroups(rows []agendaRow, today time.Time) {
	slices.SortStableFunc(rows, func(a, b agendaRow) int { return a.date.Compare(b.date) })
	var groups [5][]halyard.Block
	for _, r := range rows {
		i := 2
		switch {
		case r.date.IsZero():
			i = 4
		case r.date.Before(today):
			i = 0
		case r.date.Equal(today):
			i = 1
		case r.date.After(today.AddDate(0, 0, 7)):
			i = 3
		}
		groups[i] = append(groups[i], r.block)
	}
	for i, label := range []string{"Overdue", "Today", "Upcoming", "Later", "No date"} {
		if n := len(groups[i]); n > 0 {
			d.tile("agenda:"+strconv.Itoa(i), fmt.Sprintf("%s · %d", T(d.in, label), n), dashboardColumns, "", groups[i])
		}
	}
}

// Table cards only contain scalar properties. The optional relation column
// comes from one read of the card's list: its own filters and sort, no card
// or user filters, and at most the card's limit of rows. The rows are joined
// to the card's rows by key. A card row outside that first page gets no
// context. The join never adds rows and never shows a raw ID.
func (d *dashboardBuilder) agendaContexts(ctx context.Context, c v1.DashboardCardEntry, a sailconf.Agenda) map[string]rec {
	if a.Context == "" {
		return nil
	}
	in := d.in
	in.Args = map[string]string{"id": c.List}
	l, err := configuredList(ctx, in)
	if err != nil {
		return nil
	}
	cols := l.columns()
	i := slices.IndexFunc(cols, func(col listColumn) bool { return col.Relation == a.Context })
	if i < 0 {
		return nil
	}
	rq := l.restQuery(nil, in.Target.Read.World)
	if c.Limit > 0 {
		rq.Set("per_page", strconv.Itoa(min(c.Limit, maxListPageSize)))
	}
	path := apiPath(rq, l.plural)
	data, err := getJSON[listRead](ctx, in.API, path)
	if err != nil {
		return nil
	}
	d.watch("context:"+strconv.Itoa(c.Index), path)
	key := (&listBuild{l: l}).relKey(cols[i])
	out := map[string]rec{}
	for _, e := range data.Data {
		var r rec
		var names []string
		for _, id := range e.Relations[key] {
			related, ok := e.Included[id]
			if !ok {
				related = data.Included[id]
			}
			if related.Title == "" || related.Title == id {
				continue
			}
			names = append(names, related.Title)
			if a.Tag != "" && related.Type == a.Tag {
				color := vocab.Picked(3)
				r.FieldTags = append(r.FieldTags, vocab.Fieldtag{Field: "_context", Label: related.Title, Color: &color})
			}
		}
		if len(r.FieldTags) != len(names) {
			r.FieldTags = nil
		}
		r.field("_context", T(ctx, "Context"), strings.Join(names, ", "))
		out[e.ID] = r
	}
	return out
}
