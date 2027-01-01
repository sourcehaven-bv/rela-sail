package pages

import (
	"slices"
	"strconv"
	"strings"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	h "github.com/sourcehaven-bv/halyard/go"
)

type detailLayout struct {
	summary, quick []v1.SectionField
	sections       []detailSection
	moved          map[int]map[string]bool
}
type detailSection struct {
	label     string
	collapsed bool
	fields    []v1.SectionField
}

// Project only fields already returned for this entry. Leave specialized
// widgets, related records and unconfigured fields in their original views.
func (ec *entityCtx) detailLayout() (out detailLayout) {
	layout := ec.in.Sail.Style(ec.typ).Detail
	if len(layout) == 0 {
		return out
	}
	out.moved = map[int]map[string]bool{}
	type source struct {
		index int
		field v1.SectionField
	}
	available := map[string]source{}
	for i, s := range ec.view.Sections {
		if s.Display != "properties" || s.Source != "" && s.Source != "entry" {
			continue
		}
		for _, f := range s.Fields {
			k := f.Property
			prop, ok := ec.def.Properties[k]
			if !ok || k == ec.def.Primary || f.Inaccessible || f.Relation != "" || prop.Rows != nil {
				continue
			}
			switch kindOf(ec.schema, prop, f.Widget) {
			case kindFile, kindLongText, kindExternalRef:
				continue
			}
			if _, exists := available[k]; !exists {
				available[k] = source{i, f}
			}
		}
	}
	for _, cfg := range layout {
		src, ok := available[cfg.Property]
		if !ok {
			continue
		}
		f := src.field
		if out.moved[src.index] == nil {
			out.moved[src.index] = map[string]bool{}
		}
		out.moved[src.index][f.Property] = true
		if cfg.Place == "edit" || cfg.HideEmpty && strings.TrimSpace(strings.Join(f.Values, "")) == "" {
			continue
		}
		if !cfg.Edit {
			f.Render = "display"
		}
		switch cfg.Place {
		case "summary":
			out.summary = append(out.summary, f)
		case "quick":
			out.quick = append(out.quick, f)
		case "section":
			i := slices.IndexFunc(out.sections, func(g detailSection) bool { return g.label == cfg.Section })
			if i < 0 {
				i = len(out.sections)
				out.sections = append(out.sections, detailSection{label: cfg.Section, collapsed: cfg.Collapsed})
			}
			out.sections[i].fields = append(out.sections[i].fields, f)
		}
	}
	return out
}

func (l detailLayout) remaining(i int, fields []v1.SectionField) []v1.SectionField {
	if len(l.moved[i]) == 0 {
		return fields
	}
	return slices.DeleteFunc(slices.Clone(fields), func(f v1.SectionField) bool { return l.moved[i][f.Property] })
}

func (ec *entityCtx) appendDetails(pb *pageBuild, props *tabBuild) {
	if len(pb.detail.quick) > 0 {
		b := ec.propertiesBlock(pb, "detail:quick", pb.detail.quick)
		b.Label = T(ec.in, "Details")
		props.blocks = append(props.blocks, b)
	}
	for i, g := range pb.detail.sections {
		id := "detail:section:" + strconv.Itoa(i)
		b := ec.propertiesBlock(pb, id, g.fields)
		b.Label = g.label
		pb.tabs = append(pb.tabs, tabBuild{id: "tab:" + id, label: g.label, collapsed: g.collapsed, count: -1, blocks: []h.Block{b}})
	}
}
