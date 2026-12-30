package pages

import (
	"strings"

	halyard "github.com/sourcehaven-bv/halyard/go"
)

// Give the short toolbar action and its space counterpart one identity.
// Distinct forms of the same type can have different defaults.
func describeCreate(a *halyard.Action, in Input, form, typ string) {
	id := "type:" + typ
	label := ""
	if form != "" {
		id = "form:" + form
		if d, ok := configForm(in.Config, form); ok {
			label = d.title
			typ = d.typ
		}
	}
	if label == "" && typ != "" {
		label = Tf(in, "New %s", humanize(typ))
	}
	a.SetCommand(halyard.Command{ID: "create:" + id, Role: "create", Label: label, Group: T(in, "Create")})
}

// Only assign roles for operations defined by Sail. User text and shortcut
// hints are never interpreted as identifiers or host instructions.
func describeActions(p *halyard.Page) {
	for i := range p.Actions {
		a := &p.Actions[i]
		if a.CommandHint() != nil {
			continue
		}
		switch a.ID {
		case "edit", "duplicate", "delete", "history", "save", "cancel", "open", "filter", "sort", "copy-link", "export", "import", "refresh", "settings", "search", "inspect":
			a.SetCommand(halyard.Command{Role: a.ID})
		case "quick-entry":
			a.SetCommand(halyard.Command{ID: a.ID, Role: "create"})
		default:
			if strings.HasPrefix(a.ID, "act:") || strings.HasPrefix(a.ID, "cmd:") {
				a.SetCommand(halyard.Command{ID: a.ID})
			}
		}
	}
}

// Share the space's live sidebar. Keep the original block actions intact.
// A command is an alias of an already offered Rela navigation action and
// is dispatched through the same server-side action mapping.
func (b *sideBuild) addCommands() {
	for _, a := range b.page.Actions {
		id, ok := b.runs[a.ID]
		if !ok {
			continue
		}
		a.ID = "command:" + a.ID
		a.Scope = halyard.Scope{Level: halyard.LevelPage}
		a.SetCommand(halyard.Command{ID: "act:" + id})
		b.runs[a.ID] = id
		b.page.Actions = append(b.page.Actions, a)
	}
	b.page.Actions = append(b.page.Actions, createFromSidebar(b.ctx, b.in, b.sb)...)
}
