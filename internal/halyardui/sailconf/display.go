package sailconf

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

type TaskSection struct {
	Status     string   `yaml:"status"`
	Done       []string `yaml:"done"`
	Date       string   `yaml:"date"`
	Person     string   `yaml:"person"`
	AddLabel   string   `yaml:"add_label"`
	AddOwnType bool     `yaml:"add_own_type"`
}

type BoardStyle struct {
	HideCardIDs bool     `yaml:"hide_card_ids"`
	AddLabel    string   `yaml:"add_label"`
	CardFooter  []string `yaml:"card_footer"`
	CardAvatar  string   `yaml:"card_avatar"`
}
type ListStyle struct {
	Layout           string   `yaml:"layout"`
	Heading          string   `yaml:"heading"`
	Subtitle         string   `yaml:"subtitle"`
	Trailing         string   `yaml:"trailing"`
	Badges           []string `yaml:"badges"`
	Preview          string   `yaml:"preview"`
	Thumbnail        string   `yaml:"thumbnail"`
	Detail           string   `yaml:"detail"`
	AddLabel         string   `yaml:"add_label"`
	ListedGroupsOnly bool     `yaml:"listed_groups_only"`
	HideCheckboxes   bool     `yaml:"hide_checkboxes"`
}
type FormStyle struct {
	TemplateLabel  string `yaml:"template_label"`
	TemplateSelect *bool  `yaml:"template_select"`
	AddAnother     *bool  `yaml:"add_another"`
}

func (c *Config) Board(id string) BoardStyle {
	if c == nil {
		return BoardStyle{}
	}
	return c.Boards[id]
}
func (c *Config) List(id string) ListStyle {
	if c == nil {
		return ListStyle{}
	}
	s := c.Lists[id]
	if s.Layout == "" {
		s.Layout = c.ListLayout
	}
	return s
}
func (c *Config) Form(id string) FormStyle {
	if c == nil {
		return FormStyle{}
	}
	return c.Forms[id]
}

func (c *Config) validateDisplay(raw map[string]any, cfg *uiconf.Config) []string {
	errs := unknownIn(raw, "boards", []string{"add_label", "hide_card_ids", "card_footer", "card_avatar"})
	errs = append(errs, unknownIn(raw, "lists", []string{"add_label", "listed_groups_only", "hide_checkboxes", "layout", "heading", "subtitle", "trailing", "badges", "preview", "thumbnail", "detail"})...)
	errs = append(errs, unknownIn(raw, "forms", []string{"template_label", "template_select", "add_another"})...)
	for typ, style := range c.Types {
		path := "types." + typ + ".task_sections"
		sections := asMap(asMap(asMap(raw["types"])[typ])["task_sections"])
		for source, t := range style.TaskSections {
			errs = append(errs, uiconf.UnknownKeysIn(path+"."+source, asMap(sections[source]), []string{"status", "done", "date", "person", "add_label", "add_own_type"})...)
			if source == "" || source == "entry" || t.Status == "" || len(t.Done) == 0 || slices.Contains(t.Done, "") {
				errs = append(errs, path+"."+source+": expected a related source, status and done values")
			}
		}
		if style.ParentLine == "entry" {
			errs = append(errs, "types."+typ+".parent_line: expected a related source")
		}
	}
	for _, id := range slices.Sorted(maps.Keys(c.Boards)) {
		b := c.Boards[id]
		path := "boards." + id
		if _, ok := cfg.ViewEntityType("kanban", id); !ok {
			errs = append(errs, path+": unknown board")
		}
		if len(b.CardFooter) == 0 && (b.CardFooter != nil || b.CardAvatar != "") {
			errs = append(errs, path+".card_footer: expected at least one field")
		}
		for i, k := range b.CardFooter {
			if strings.TrimSpace(k) == "" || slices.Contains(b.CardFooter[:i], k) {
				errs = append(errs, fmt.Sprintf("%s.card_footer[%d]: empty or repeated field", path, i))
			}
		}
	}
	validLayout := func(layout string) bool {
		return slices.Contains([]string{"", "automatic", "table", "split", "comparison"}, layout)
	}
	if !validLayout(c.ListLayout) {
		errs = append(errs, "list_layout: unknown presentation")
	}
	for _, id := range slices.Sorted(maps.Keys(c.Lists)) {
		style := c.Lists[id]
		if !validLayout(style.Layout) {
			errs = append(errs, "lists."+id+": unknown presentation")
		}
		if typ, ok := cfg.ViewEntityType("list", id); ok && style.Detail != "" && (typ == "" || c.Screens[style.Detail].For != typ) {
			errs = append(errs, "lists."+id+": choose an item screen for this record type")
		}
		if _, ok := cfg.ViewEntityType("list", id); !ok {
			errs = append(errs, "lists."+id+": unknown list")
		}
	}
	for _, id := range slices.Sorted(maps.Keys(c.Forms)) {
		if _, ok := cfg.FormEntityType(id); !ok {
			errs = append(errs, "forms."+id+": unknown form")
		}
		f := c.Forms[id]
		if f.TemplateSelect != nil && !*f.TemplateSelect && f.TemplateLabel != "" {
			errs = append(errs, "forms."+id+": hidden template cannot have a label")
		}
	}
	return errs
}
