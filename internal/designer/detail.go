//go:build sqlite

package designer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
	h "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
	"github.com/sourcehaven-bv/halyard/go/server"
)

func isDetailPath(path []string) bool {
	return len(path) == 4 && path[0] == "sail" && path[1] == "types" && path[3] == "detail"
}

type detailField = sailconf.DetailField

func detailPath(typ string) []string { return []string{"sail", "types", typ, "detail"} }

func (d design) detailProperties(typ string) object {
	entity := obj(obj(d.schema["entities"])[typ])
	primary := text(entity["display_property"])
	if primary == "" {
		primary = "title"
	}
	out := object{}
	for k, v := range obj(entity["properties"]) {
		prop := obj(v)
		if k == primary || prop["rows"] != nil || obj(prop["display"])["image"] == true {
			continue
		}
		switch text(prop["type"]) {
		case "file", "image", "markdown", "longtext", "external_ref":
			continue
		}
		out[k] = v
	}
	return out
}

func (d design) detailFields(typ string) ([]detailField, error) {
	v, exists := d.resolve(detailPath(typ))
	var fields []detailField
	if exists {
		data, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&fields); err != nil {
			return nil, fmt.Errorf("invalid detail layout: %w", err)
		}
		if err := sailconf.CheckDetail(fields); err != nil {
			return nil, err
		}
	}
	props := d.detailProperties(typ)
	for _, f := range fields {
		if props[f.Property] == nil {
			return nil, fmt.Errorf("choose a detail field belonging to %s instead of %q", typ, f.Property)
		}
	}
	return fields, nil
}

func (d Draft) detailPage(p screen, x []string) (*h.Page, error) {
	if len(x) < 2 || len(x) > 3 || d.properties(x[1]) == nil {
		return nil, server.ErrNotFound
	}
	typ := x[1]
	props := d.result.detailProperties(typ)
	fields, err := d.result.detailFields(typ)
	if err != nil {
		return nil, err
	}
	name := func(k string) string { return label(obj(props[k]), title(k)) }
	if len(x) == 2 {
		p.Title = "Detail layout"
		if len(props) == 0 {
			p.row("No additional fields", "Add a date, choice or other short field to customize this record.", "")
			return p.Page, nil
		}
		if len(fields) > 0 {
			p.row("Reorder fields", "Arrange fields within the summary and each section", studio("detail", typ, ""))
			p.action("reset", "Reset layout", "Restore the original view for this entity? Your fields and records stay intact.")
		} else {
			p.row("Use the existing view", "Choose a field below to customize its position. Unplaced fields keep their current controls.", "")
		}
		if p.apple {
			p.row("Suggest a layout", "Apple Intelligence", route("assistant", detailPath(typ)...))
		}
		grouped := map[string][]detailField{}
		names := []string{"Summary", "Quick edits"}
		for _, f := range fields {
			heading := map[string]string{"summary": "Summary", "quick": "Quick edits", "edit": "Edit only"}[f.Place]
			if f.Place == "section" {
				heading = "Section · " + f.Section
				if !slices.Contains(names, heading) {
					names = append(names, heading)
				}
			}
			grouped[heading] = append(grouped[heading], f)
			delete(props, f.Property)
		}
		for _, heading := range append(names, "Edit only") {
			first := len(p.Blocks)
			for _, f := range grouped[heading] {
				var info []string
				if f.Place != "edit" {
					if f.Edit {
						info = append(info, "Quick changes")
					} else {
						info = append(info, "Read only")
					}
				}
				if f.HideEmpty {
					info = append(info, "Hide when empty")
				}
				if f.Collapsed {
					info = append(info, "Starts closed")
				}
				p.row(label(obj(d.properties(typ)[f.Property]), title(f.Property)), strings.Join(info, " · "), studio("detail", typ, f.Property))
			}
			p.group(first, heading)
		}
		first := len(p.Blocks)
		for _, k := range sortedKeys(props) {
			p.row(name(k), "", studio("detail", typ, k))
		}
		p.group(first, "Original placement")
		return p.Page, nil
	}
	if x[2] == "" {
		if len(fields) == 0 {
			return nil, server.ErrNotFound
		}
		var keys []string
		for _, f := range fields {
			keys = append(keys, f.Property)
		}
		p.Title = "Field order"
		pages.EditorForm(p.Page, "Apply", []input{{Name: "order", Label: "Field order", Type: "text", Required: true, Value: strings.Join(keys, ", "), Help: "Arrange the field names separated by commas. Each section follows this order."}})
		return p.Page, nil
	}
	k := x[2]
	if props[k] == nil {
		return nil, server.ErrNotFound
	}
	f := detailField{Property: k, Place: "quick", Edit: true}
	if i := detailIndex(fields, k); i >= 0 {
		f = fields[i]
		p.action("restore", "Restore original placement", "")
	}
	p.Title = name(k)
	places := []baseline.Choice{{Value: "summary", Label: "Summary"}, {Value: "quick", Label: "Quick edit area"}, {Value: "section", Label: "Named section"}, {Value: "edit", Label: "Edit only"}}
	pages.EditorForm(p.Page, "Apply", []input{
		{Name: "place", Label: "Show in", Type: "choice", Value: f.Place, Choices: places, Required: true, Help: "Summary appears near the title. Edit only hides the field while reading and leaves the full edit form unchanged."},
		{Name: "edit", Type: "boolean", Label: "Allow quick changes", Value: f.Edit, Help: "Select the value to edit it. Existing permissions still apply."},
		{Name: "hide_empty", Type: "boolean", Label: "Hide when empty", Value: f.HideEmpty},
		{Name: "section", Type: "text", Label: "Section name", Value: f.Section, Help: "For a named section, use the same name to group fields together."},
		{Name: "collapsed", Type: "boolean", Label: "Start section closed", Value: f.Collapsed, Help: "Applies to every field in this named section."},
	})
	pages.EditorVisibility(p.Page, "place", map[string]string{"section": "form.place == 'section'", "collapsed": "form.place == 'section'", "edit": "form.place != 'edit'", "hide_empty": "form.place != 'edit'"})
	return p.Page, nil
}

func detailIndex(fields []detailField, k string) int {
	return slices.IndexFunc(fields, func(f detailField) bool { return f.Property == k })
}

func (d Draft) detailEdit(x []string, s *h.Submit) (string, []*Setting, error) {
	if len(x) < 2 || len(x) > 3 || d.properties(x[1]) == nil {
		return "", nil, server.ErrNotFound
	}
	typ := x[1]
	fields, err := d.result.detailFields(typ)
	if err != nil {
		return "", nil, err
	}
	path := detailPath(typ)
	to := studio("detail", typ)
	v := s.Values
	switch {
	case len(x) == 2 && s.Action == "reset":
		fields = nil
	case len(x) != 3:
		return "", nil, server.ErrNotFound
	case x[2] == "" && s.Action == "save":
		var ordered []detailField
		for _, part := range strings.Split(text(v["order"]), ",") {
			i := detailIndex(fields, strings.TrimSpace(part))
			if i < 0 {
				return "", nil, errors.New("keep all field names in the order")
			}
			ordered = append(ordered, fields[i])
		}
		if len(fields) != len(ordered) {
			return "", nil, errors.New("include each field once")
		}
		fields = ordered
	default:
		k := x[2]
		if k == "" || d.result.detailProperties(typ)[k] == nil {
			return "", nil, server.ErrNotFound
		}
		i := detailIndex(fields, k)
		switch s.Action {
		case "restore":
			if i < 0 {
				return "", nil, server.ErrNotFound
			}
			fields = slices.Delete(fields, i, i+1)
		case "save":
			f := detailField{Property: k, Place: text(v["place"])}
			if f.Place != "edit" {
				f.Edit = v["edit"] == true
				f.HideEmpty = v["hide_empty"] == true
			}
			if f.Place == "section" {
				f.Section = strings.TrimSpace(text(v["section"]))
				f.Collapsed = v["collapsed"] == true
				for j, g := range fields {
					if g.Section == f.Section && g.Place == "section" {
						fields[j].Collapsed = f.Collapsed
					}
				}
			}
			if i < 0 {
				fields = append(fields, f)
			} else {
				fields[i] = f
			}
		default:
			return "", nil, server.ErrNotFound
		}
	}
	if err := sailconf.CheckDetail(fields); err != nil {
		return "", nil, err
	}
	if len(fields) == 0 {
		return to, []*Setting{setting("remove", nil, path...)}, nil
	}
	return to, []*Setting{setting("set", fields, path...)}, nil
}
