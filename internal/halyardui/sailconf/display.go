package sailconf

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

type TaskSection struct {
	Complete   string   `yaml:"complete"`
	Reopen     string   `yaml:"reopen"`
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

// BinaryControl maps a field to a two-state control. Only completion
// carries the additional meaning of finished work.
func BinaryControl(kind string) bool {
	switch kind {
	case "checkbox", "completion", "favourite", "flag", "pin", "switch":
		return true
	}
	return false
}

type ListStyle struct {
	Density string `yaml:"density"`
	Leading string `yaml:"leading"`
	Control string `yaml:"control"`
	On      string `yaml:"on"`
	Off     string `yaml:"off"`
	Symbol  string `yaml:"symbol"`

	Creation         string   `yaml:"creation"`
	Primary          string   `yaml:"primary"`
	Notes            string   `yaml:"notes"`
	Quick            []string `yaml:"quick"`
	AfterCreate      string   `yaml:"after_create"`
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
	if s.Creation == "" {
		s.Creation = c.Creation
	}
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
	errs = append(errs, unknownIn(raw, "lists", []string{"density", "leading", "control", "on", "off", "symbol", "add_label", "listed_groups_only", "hide_checkboxes", "creation", "primary", "notes", "quick", "after_create", "layout", "heading", "subtitle", "trailing", "badges", "preview", "thumbnail", "detail"})...)
	errs = append(errs, unknownIn(raw, "forms", []string{"template_label", "template_select", "add_another"})...)
	for typ, style := range c.Types {
		path := "types." + typ + ".task_sections"
		sections := asMap(asMap(asMap(raw["types"])[typ])["task_sections"])
		for source, t := range style.TaskSections {
			errs = append(errs, uiconf.UnknownKeysIn(path+"."+source, asMap(sections[source]), []string{"status", "done", "complete", "reopen", "date", "person", "add_label", "add_own_type"})...)
			if (t.Complete != "" || t.Reopen != "") && (t.Complete == "" || !slices.Contains(t.Done, t.Complete) || t.Reopen == "" || slices.Contains(t.Done, t.Reopen)) {
				errs = append(errs, path+"."+source+": choose a done value for complete and an unfinished value for reopen")
			}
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
	validCreation := func(mode string) bool { return slices.Contains([]string{"", "automatic", "inline", "form"}, mode) }
	if !validCreation(c.Creation) {
		errs = append(errs, "creation: choose automatic, inline or form")
	}
	if !validLayout(c.ListLayout) {
		errs = append(errs, "list_layout: unknown presentation")
	}
	for _, id := range slices.Sorted(maps.Keys(c.Lists)) {
		style := c.Lists[id]
		if !validCreation(style.Creation) || !slices.Contains([]string{"", "stay", "open", "another"}, style.AfterCreate) {
			errs = append(errs, "lists."+id+": unknown creation setting")
		}
		if len(style.Quick) > 3 || slices.Contains(style.Quick, "") || len(slices.Compact(slices.Sorted(slices.Values(style.Quick)))) != len(style.Quick) {
			errs = append(errs, "lists."+id+": choose up to three distinct quick actions")
		}
		if !slices.Contains([]string{"", "compact", "comfortable"}, style.Density) || (!BinaryControl(style.Leading) && !slices.Contains([]string{"", "image", "icon", "status", "pill", "none"}, style.Leading)) {
			errs = append(errs, "lists."+id+": unknown density or leading control")
		}
		if (BinaryControl(style.Leading) || style.Leading == "pill" || style.Leading == "status") && style.Control == "" || style.Leading == "icon" && style.Symbol == "" || BinaryControl(style.Leading) && ((style.On == "") != (style.Off == "") || style.On != "" && style.On == style.Off) {
			errs = append(errs, "lists."+id+": choose a control field and distinct on and off values or an icon")
		}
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
