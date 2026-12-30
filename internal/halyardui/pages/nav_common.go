package pages

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// sidePath is the path of the side page for a screen at t: the side page
// of t's space, so switching space switches the sidebar.
func sidePath(t Target) string {
	if t.Space != "" {
		return "/s/" + url.PathEscape(t.Space) + "/_side"
	}
	return "/_side"
}

// PeekRegion is the id of the flyout region; PeekType its type. A sidebar
// entry with `open: flyout`, such as "Mijn taken", opens its list or dashboard there.
// Navigation from it resets the screen stack.
const (
	PeekRegion = "peek"
	PeekType   = vocab.TypeFlyoutV1
)

// regions is the region list of a screen: the flyout. Every screen
// declares it, so a menu entry that names it opens there on every screen
// (core 10.2.3). A client without flyout@1 opens such an entry as a
// screen.
func regions() []halyard.Region {
	return []halyard.Region{{ID: PeekRegion, Type: PeekType}}
}

// InspectorRegion is the id of the trailing details panel; InspectorType
// its type. Navigation from it pushes onto the screen stack.
const (
	InspectorRegion = "inspector"
	InspectorType   = vocab.TypeInspectorV1
)

// withInspector adds the inspector region to p's regions. An open action
// that names InspectorRegion opens its page there; a client without
// inspector@1 opens it as a screen (core 10.2.3).
func withInspector(p *halyard.Page) *halyard.Page {
	p.Regions = append(p.Regions, halyard.Region{ID: InspectorRegion, Type: InspectorType})
	return p
}

// panelParam marks the path of a page opened in a region: "1" in the
// inspector, panelPeek in the flyout. The router gives such a page an
// "Open as page" action to the same path without it.
const (
	panelParam = "panel"
	panelPeek  = "peek"
)

// inPanel makes open action a open its page in the inspector region, with
// panelParam on its path.
func inPanel(a halyard.Action) halyard.Action {
	return inRegion(a, InspectorRegion, "1")
}

// inPanelOf is inPanel for an action of the page at t: when t is open in
// the flyout, a opens its page in the flyout too, beside the page at t
// (vocabulary section 17).
func inPanelOf(t Target, a halyard.Action) halyard.Action {
	if t.Query.Get(panelParam) == panelPeek {
		return inRegion(a, PeekRegion, panelPeek)
	}
	return inPanel(a)
}

// inRegion makes open action a open its page in region, with panelParam
// set to mark on its path.
func inRegion(a halyard.Action, region, mark string) halyard.Action {
	a.Region = region
	sep := "?"
	if strings.Contains(a.To, "?") {
		sep = "&"
	}
	a.To += sep + panelParam + "=" + mark
	return a
}

// peekPath is path marked as opened in the flyout.
func peekPath(path string) string {
	return inRegion(halyard.Action{To: path}, PeekRegion, panelPeek).To
}

// withPanel gives p the sidebar of t's space and the inspector region.
func withPanel(p *halyard.Page, t Target) *halyard.Page {
	return withInspector(withSide(p, t))
}

// FlyoutScreen resolves a sidebar flyout to its standalone page for
// clients that reserve their side pane for details.
func FlyoutScreen(region, path string) string {
	if region != PeekRegion || !validPath(path) {
		return ""
	}
	base, raw, _ := strings.Cut(path, "?")
	q, err := url.ParseQuery(raw)
	if err != nil || q.Get(panelParam) != panelPeek {
		return ""
	}
	q.Del(panelParam)
	q.Del(bodyEditParam)
	return queryWith(base, q)
}

// openAsPage is the page action of a page opened in the inspector: it
// opens the same path, without panelParam, as a screen.
func openAsPage(l Lang, t Target) halyard.Action {
	q := cloneQuery(t.Query)
	q.Del(panelParam)
	q.Del(bodyEditParam)
	return halyard.Action{Kind: halyard.KindOpen, ID: "open-page", Label: T(l, "Open as page"),
		Scope: halyard.Scope{Level: halyard.LevelPage}, To: queryWith(formPath(t), q)}
}

// withSide gives p the side page of t's space as its menu (core 10.6) and
// the flyout region.
func withSide(p *halyard.Page, t Target) *halyard.Page {
	p.Menu, p.Regions = sidePath(t), regions()
	return p
}

// inSpace is href inside space: "/s/<space>" before it. An empty space
// leaves href as it is. The dashboard's href "/" becomes "/dashboard".
func inSpace(space, href string) string {
	if href == "/" {
		href = "/dashboard"
	}
	if space == "" {
		return href
	}
	return "/s/" + url.PathEscape(space) + href
}

// validPath reports whether p passes the core 10.1 path rules: a leading
// "/", no "//" at the start, no control characters, no fragment, at most
// 2048 bytes.
func validPath(p string) bool {
	if p == "" || len(p) > maxPathBytes || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") ||
		strings.Contains(p, "#") {

		return false
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// navAction is the navigation action of block id to path to.
func navAction(id, label, block, to string) halyard.Action {
	return halyard.Action{Kind: halyard.KindOpen,
		ID: id, Label: label, To: to,
		Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{ID: block}},
	}
}

// pageNav is a page-level navigation action.
func pageNav(id, label, to string) halyard.Action {
	return halyard.Action{Kind: halyard.KindOpen, ID: id, Label: label, To: to,
		Scope: halyard.Scope{Level: halyard.LevelPage}}
}

// toneOf maps a rela status tone (dataentryconfig.NavStatusTone*) to a
// vocabulary tone: error is danger, warning is warning, info and new are
// info, success is success. Anything else is neutral.
func toneOf(relaTone string) string {
	switch relaTone {
	case "error", "danger":
		return vocab.ToneDanger
	case "warning":
		return vocab.ToneWarning
	case "info", "new":
		return vocab.ToneInfo
	case "success", "done":
		return vocab.ToneSuccess
	}
	return vocab.ToneNeutral
}

// relaIcons maps rela's icon names to the vocabulary icon set (vocabulary
// section 10). A name without an entry draws no icon.
var relaIcons = map[string]string{
	"inbox": "inbox", "search": "search", "warning": "bell", "list": "list", "bug": "bug",
	"star": "star", "settings": "settings", "help": "document", "history": "clock",
	"checklist": "list", "workflow": "flow", "calendar": "calendar", "gantt": "timeline",
	"timeline": "timeline", "kanban": "board", "board": "board", "dashboard": "dashboard",
	"home": "home", "chart": "chart", "document": "document", "file": "document",
	"folder": "folder", "link": "link", "lock": "lock", "user": "user", "users": "users",
	"tag": "tag", "archive": "archive", "trash": "trash", "bell": "bell", "clock": "clock",
	"table": "table", "grid": "table", "plus": "plus", "pile": "archive", "bookmark": "star",
	"cloud": "folder", "apps": "dashboard", "rocket": "flow", "milestone": "timeline",
	"idea": "star", "layers": "folder", "sankey": "chart", "graph": "chart",
}

// iconOf is the vocabulary icon for rela's icon name.
func iconOf(relaIcon string) string { return relaIcons[relaIcon] }

// hrefIcon guesses the icon of a nav entry from its href, as the SPA
// derives one when the config names none.
func hrefIcon(href string) string {
	seg := strings.SplitN(strings.TrimPrefix(href, "/"), "/", 2)[0]
	switch seg {
	case "list":
		return "list"
	case "kanban":
		return "board"
	case "calendar":
		return "calendar"
	case "gantt":
		return "timeline"
	case "grid":
		return "table"
	case "sankey":
		return "chart"
	case "dashboard", "":
		return "dashboard"
	case "document":
		return "document"
	case "entity", "p":
		return "document"
	}
	return ""
}

// ids makes block ids unique: a repeat of base gets ":2", ":3" and so on.
type ids map[string]int

func (m ids) next(base string) string {
	n := m[base]
	m[base] = n + 1
	if n == 0 {
		return base
	}
	return base + ":" + strconv.Itoa(n+1)
}

// queryWith is path p with q, sorted by key.
func queryWith(p string, q url.Values) string {
	if len(q) == 0 {
		return p
	}
	return p + "?" + q.Encode()
}

// atoiOr is the positive integer s, or def.
func atoiOr(s string, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return def
	}
	return n
}

// strProp is v as display text: a string as it is, a list joined with ", ",
// anything else through valueText.
func strProp(v any) string {
	switch t := v.(type) {
	case []any:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			parts = append(parts, strProp(x))
		}
		return strings.Join(parts, ", ")
	case bool:
		if t {
			return "yes"
		}
		return "no"
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return valueText(v)
}

// SetSide gives p the side page of its space as its menu (core 10.6):
// /_side, or /s/<space>/_side for a page in a space, and the flyout when p
// declares no regions. The side page names itself, so as a screen it shows
// its own space's menu, and gets no regions. The provider calls it for
// every page, so routes need not.
func SetSide(p *halyard.Page, t Target) {
	if p == nil {
		return
	}
	describeActions(p)
	if len(t.Segs) == 1 && t.Segs[0] == "_side" {
		p.Menu = sidePath(t)
		return
	}
	if p.Menu == "" {
		p.Menu = sidePath(t)
	}
	if p.CommandPath == "" {
		p.CommandPath = p.Menu
	}
	if p.Regions == nil {
		p.Regions = regions()
	}
}

// Carry the space policy only on the two entry points it governs. A
// list task or a relation picker can open the same form with its own
// return behaviour.
func spaceCreatePath(path string, sb *v1.SidebarResponse) string {
	if sb.AfterCreate == "stay" {
		return path + "?after_create=stay"
	}
	return path + "?after_create=open"
}

// spaceCreateActions are the SPA's "Create" menu of a page in in's space:
// one task action per type the space offers (`create:` in the space
// config, as GET /_sidebar answers it for the user), to the type's create
// form or else its default form. Each carries props.menu "Create", in the
// interface language, so a client can group them. A failed read offers
// none.
func spaceCreateActions(ctx context.Context, in Input) []halyard.Action {
	if in.Config == nil || len(in.Config.Spaces) == 0 {
		return nil
	}
	sb, err := getJSON[v1.SidebarResponse](ctx, in.API, sidebarPath(in.Target.Space))
	if err != nil {
		return nil
	}
	return createFromSidebar(ctx, in, sb)
}

func createFromSidebar(ctx context.Context, in Input, sb *v1.SidebarResponse) []halyard.Action {
	if sb == nil {
		return nil
	}
	var out []halyard.Action
	for _, c := range sb.Create {
		to := "/new/" + url.PathEscape(c.Type)
		if c.Form != "" {
			to = EntryPath("form", c.Form)
		}
		out = append(out, halyard.Action{Kind: halyard.KindOpen, ID: "create:" + c.Type, Label: orStr(c.Label, c.Type),
			Scope: halyard.Scope{Level: halyard.LevelPage}, To: inSpace(in.Target.Space, spaceCreatePath(to, sb)), Intent: "task",
			Props: map[string]any{"menu": T(ctx, "Create")}})
		describeCreate(&out[len(out)-1], in, c.Form, c.Type)
	}
	// The Halyard palette indexes page actions. Offer quick entry only
	// for a create form already offered to this reader by the sidebar.
	if in.Config == nil || in.Config.App.QuickEntry == nil || in.Target.Read.AsOf != "" || in.Target.Read.World != "" {
		return out
	}
	id := in.Config.App.QuickEntry.Form
	d, ok := configForm(in.Config, id)
	if !ok || d.edit {
		return out
	}
	for _, c := range sb.Create {
		if c.Type == d.typ && c.Form == id {
			out = append(out, halyard.Action{ID: "quick-entry", Key: "q", Label: T(ctx, "Quick entry"), Kind: halyard.KindOpen,
				Scope: halyard.Scope{Level: halyard.LevelPage}, To: inSpace(in.Target.Space, "/quick"), Intent: "task",
				Props: halyard.Props{"menu": T(ctx, "Create")}})
			break
		}
	}
	return out
}
