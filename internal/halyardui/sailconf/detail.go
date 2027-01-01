package sailconf

import (
	"fmt"
	"strings"
)

// DetailField places a scalar from an authorized record view. Empty Detail
// keeps the original view. Edit controls quick changes, never permissions.
type DetailField struct {
	Property  string `yaml:"property" json:"property"`
	Place     string `yaml:"place" json:"place"`
	Section   string `yaml:"section,omitempty" json:"section,omitempty"`
	Edit      bool   `yaml:"edit,omitempty" json:"edit,omitempty"`
	HideEmpty bool   `yaml:"hide_empty,omitempty" json:"hide_empty,omitempty"`
	Collapsed bool   `yaml:"collapsed,omitempty" json:"collapsed,omitempty"`
}

func CheckDetail(fields []DetailField) error {
	seen := map[string]bool{}
	sections := map[string]bool{}
	for _, f := range fields {
		if strings.TrimSpace(f.Property) == "" || seen[f.Property] {
			return fmt.Errorf("choose a distinct property for each position (%q)", f.Property)
		}
		seen[f.Property] = true
		if f.Place != "section" && (f.Section != "" || f.Collapsed) {
			return fmt.Errorf("%s: only named sections can fold", f.Property)
		}
		switch f.Place {
		case "summary", "quick":
		case "edit":
			if f.Edit || f.HideEmpty {
				return fmt.Errorf("%s: edit-only fields have no detail controls", f.Property)
			}
		case "section":
			if strings.TrimSpace(f.Section) == "" {
				return fmt.Errorf("%s: name the section", f.Property)
			}
			if folded, ok := sections[f.Section]; ok && folded != f.Collapsed {
				return fmt.Errorf("%s: choose one initial state for the whole section", f.Section)
			}
			sections[f.Section] = f.Collapsed
		default:
			return fmt.Errorf("%s: choose summary, quick, section or edit", f.Property)
		}
	}
	return nil
}
