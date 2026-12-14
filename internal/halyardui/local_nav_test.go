package halyardui_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

// navCaps are the caps of a client that draws the nav pages.
var navCaps = strings.Join([]string{vocab.TypeNavV1, vocab.TypeRecordV1, vocab.TypePlacesV1, vocab.TypeGroupV1,
	vocab.TypeTableV1, vocab.TypeBoardV1, vocab.TypeToneV1, vocab.TypeIconV1,
	halyard.NavCap, halyard.ManyCap}, ",")

const navDataEntry = `app:
  name: Test App
lists:
  open:
    entity_type: ticket
    title: Open tickets
    columns:
      - property: title
        sortable: true
      - property: status
kanbans:
  board:
    entity_type: ticket
    title: Board
    column_property: status
    columns:
      - value: open
      - value: done
    card:
      title: title
navigation:
  - group: Work
    items:
      - label: Open
        list: open
      - label: Board
        kanban: board
`

// navProject has a list, a board and navigation, and three tickets.
func navProject(t *testing.T) http.Handler {
	t.Helper()
	return openProject(t, fixture{
		dataEntry: navDataEntry,
		entities: []testEntity{
			ent("TKT-1", "ticket", "title", "one", "status", "open"),
			ent("TKT-2", "ticket", "title", "two", "status", "open"),
			ent("TKT-3", "ticket", "title", "three", "status", "done"),
		},
	}).handler
}

func TestLocalNav_SidePage(t *testing.T) {
	h := navProject(t)
	p := decodePage(t, halyardPage(h, "/_side", navCaps))
	if p.Lens != vocab.TypeNavV1 || p.Title != "Test App" {
		t.Fatalf("side page = %q %q", p.Lens, p.Title)
	}
	var labels []string
	for _, b := range p.Blocks {
		labels = append(labels, b.Label)
	}
	for _, want := range []string{"Search", "Open", "Board", "Settings"} {
		if !slices.Contains(labels, want) {
			t.Errorf("side page entries %v lack %q", labels, want)
		}
	}
	list := decodePage(t, halyardPage(h, "/list/open", navCaps))
	if list.Menu != "/_side" {
		t.Errorf("list menu = %q", list.Menu)
	}
	// Every client offers the menu (core 10.6); one without flyout@1 gets
	// no flyout region.
	if bare := decodePage(t, halyardPage(h, "/list/open", vocab.TypeTableV1+","+vocab.TypeRecordV1)); bare.Menu != "/_side" || len(bare.Regions) != 0 {
		t.Errorf("bare client: menu %q regions %+v", bare.Menu, bare.Regions)
	}
}

func TestLocalNav_ListAndBoard(t *testing.T) {
	h := navProject(t)
	list := decodePage(t, halyardPage(h, "/list/open?sort=-title", navCaps))
	if rows := withoutInputs(list.Blocks); list.Lens != vocab.TypeTableV1 || len(rows) != 3 || rows[0].ID != "TKT-2" || len(list.Props["columns"].([]any)) != 1 {
		t.Fatalf("list = %q %+v", list.Lens, list.Blocks)
	}
	board := decodePage(t, halyardPage(h, "/kanban/board", navCaps))
	if board.Lens != vocab.TypeBoardV1 || len(board.Markup) != 3 || board.Markup[2].Kind != baseline.TypeFormV1 {
		t.Fatalf("board = %q %+v", board.Lens, board.Markup)
	}
	tok := blockByID(board, "TKT-1").V["status"]
	out := submit(t, h, halyard.Submit{
		Path: board.Path, Position: board.Position, Action: "move", Subject: "TKT-1", Target: "lane:done",
		Preconditions: map[string]string{"status": tok},
	}, navCaps)
	if out.Outcome != halyard.Stored {
		t.Fatalf("move = %+v", out)
	}
	out = submit(t, h, halyard.Submit{
		Path: board.Path, Position: board.Position, Action: "move", Subject: "TKT-1", Target: "lane:open",
		Preconditions: map[string]string{"status": tok},
	}, navCaps)
	if out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeStale {
		t.Errorf("move with an old token = %+v", out)
	}
	board = decodePage(t, halyardPage(h, "/kanban/board", navCaps))
	if n := len(withoutInputs(board.Blocks)); n != 3 || board.Markup[1].Start != "TKT-1" && board.Markup[1].End != "TKT-1" {
		t.Errorf("board after move = %+v", board.Markup)
	}

	// A bulk delete through the binding.
	list = decodePage(t, halyardPage(h, "/list/open", navCaps))
	out = submit(t, h, halyard.Submit{
		Path: list.Path, Position: list.Position, Action: "delete", Subjects: []string{"TKT-2", "TKT-3"},
	}, navCaps)
	if out.Outcome != halyard.Stored {
		t.Fatalf("bulk delete = %+v", out)
	}
	if after := decodePage(t, halyardPage(h, "/list/open", navCaps)); len(withoutInputs(after.Blocks)) != 1 {
		t.Errorf("list after bulk delete = %+v", after.Blocks)
	}
}

// Every page names the side page of its space as its menu, also one no
// nav route builds.
func TestLocalNav_SideOnEveryPage(t *testing.T) {
	h := navProject(t)
	if p := decodePage(t, halyardPage(h, "/s/team/entity/ticket/TKT-1", navCaps)); p.Menu != "/s/team/_side" {
		t.Errorf("entity page menu = %q", p.Menu)
	}
	rec := serveGet(h, halyardui.Prefix+"/shell?caps="+navCaps)
	if !strings.Contains(rec.Body.String(), `"menu":"/_side"`) {
		t.Errorf("shell = %s", rec.Body)
	}
}

// A client without the vocabulary gets entry@1 rows and section@1 lanes,
// and the actions whose selectors named row@1 or lane@1 name the fallback,
// so they still apply (vocabulary section 7).
func TestLocalNav_FallbackKeepsActions(t *testing.T) {
	h := navProject(t)
	list := decodePage(t, halyardPage(h, "/list/open", ""))
	for _, a := range list.Actions {
		if a.ID == "open" && a.Scope.Target.Selector["type"] != baseline.TypeEntryV1 {
			t.Errorf("open selector = %v, want the entry fallback", a.Scope.Target.Selector)
		}
	}
	out := submit(t, h, halyard.Submit{Path: list.Path, Position: list.Position, Action: "delete", Subject: "TKT-3"}, "")
	if out.Outcome != halyard.Stored {
		t.Errorf("delete without caps = %+v", out)
	}
	board := decodePage(t, halyardPage(h, "/kanban/board", ""))
	tok := blockByID(board, "TKT-1").V["status"]
	out = submit(t, h, halyard.Submit{
		Path: board.Path, Position: board.Position, Action: "move", Subject: "TKT-1", Target: "lane:done",
		Preconditions: map[string]string{"status": tok}}, "")
	if out.Outcome != halyard.Stored {
		t.Errorf("move without caps = %+v", out)
	}
}

// A client with only the baseline caps sees what a full client sees on the
// list, board, entity and side pages: every block keeps its class and
// tokens, its key, field values and text are in its entry@1, and every
// action is still offered (vocabulary section 7).
func TestLocalNav_BaselineKeepsContent(t *testing.T) {
	h := navProject(t)
	full := navCaps + "," + entityCaps
	for _, path := range []string{"/list/open", "/kanban/board", "/entity/ticket/TKT-1", "/_side"} {
		t.Run(path, func(t *testing.T) {
			rich := decodePage(t, halyardPage(h, path, full))
			bare := decodePage(t, halyardPage(h, path, ""))
			if len(bare.Blocks) != len(rich.Blocks) || len(bare.Markup) != len(rich.Markup) {
				t.Fatalf("baseline page has %d blocks and %d markup, full %d and %d",
					len(bare.Blocks), len(bare.Markup), len(rich.Blocks), len(rich.Markup))
			}
			checked := 0
			for i, b := range bare.Blocks {
				r := rich.Blocks[i]
				if b.Type == baseline.TypeInputV1 && r.Type == b.Type && b.ID == r.ID {
					// A form's inputs are baseline blocks: the same on both.
					continue
				}
				if b.ID != r.ID || b.Type != baseline.TypeEntryV1 || b.Class != r.Class || !maps.Equal(b.V, r.V) {
					t.Errorf("block %s: %s class %q tokens %v, full %s class %q tokens %v",
						b.ID, b.Type, b.Class, b.V, r.ID, r.Class, r.V)
					continue
				}
				shown := entryText(t, b.Props)
				for _, want := range visible(r.Props) {
					checked++
					if !strings.Contains(shown, want) {
						t.Errorf("block %s: entry %q lacks %q", b.ID, shown, want)
					}
				}
			}
			if checked == 0 && path != "/_side" {
				t.Error("no key, field or text to compare")
			}
			for _, mk := range bare.Markup {
				if mk.Kind != baseline.TypeSectionV1 && mk.Kind != baseline.TypeFormV1 {
					t.Errorf("markup %s is %s", mk.ID, mk.Kind)
				}
			}
			ids := func(p *halyard.Page) []string {
				var out []string
				for _, a := range p.Actions {
					out = append(out, a.ID)
				}
				return out
			}
			if !slices.Equal(ids(bare), ids(rich)) {
				t.Errorf("baseline actions %v, full %v", ids(bare), ids(rich))
			}
		})
	}
}

// entryText is the outline text of entry@1 props: field values and text.
func entryText(t *testing.T, props halyard.Props) string {
	t.Helper()
	b, _ := json.Marshal(props)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	e, _, ok := baseline.DecodeEntryV1(m)
	if !ok {
		t.Fatalf("props %s are not an entry@1", b)
	}
	parts := []string{e.Text}
	for _, f := range e.Fields {
		parts = append(parts, f.Label+": "+f.Value)
	}
	return strings.Join(parts, "\n")
}

// visible lists what a user must see of a block's props: its key, the
// values of its fields and its text.
func visible(props halyard.Props) []string {
	b, _ := json.Marshal(props)
	var m struct {
		Key    string `json:"key"`
		Text   string `json:"text"`
		Fields []struct {
			Value string `json:"value"`
		} `json:"fields"`
	}
	_ = json.Unmarshal(b, &m)
	out := []string{}
	for _, s := range []string{m.Key, m.Text} {
		if s != "" {
			out = append(out, s)
		}
	}
	for _, f := range m.Fields {
		if f.Value != "" {
			out = append(out, f.Value)
		}
	}
	return out
}

// A list page and a board show only the rows their config admits, as the
// SPA does: rela applies a view's condition through list_id or kanban_id,
// and the mapper sends its static filters on the read.
func TestLocalNav_ListAndBoardFilters(t *testing.T) {
	h := openProject(t, fixture{
		dataEntry: `app:
  name: Test App
lists:
  cond:
    entity_type: ticket
    title: Cond
    columns: [{property: title}, {property: status}]
    condition: "entity.status == 'done'"
  static:
    entity_type: ticket
    title: Static
    columns: [{property: title}, {property: status}]
    filters:
      - {property: status, operator: in, value: open}
kanbans:
  cond:
    entity_type: ticket
    title: Cond
    column_property: status
    condition: "entity.status == 'done'"
    columns: [{value: open}, {value: done}]
    card: {title: title}
  static:
    entity_type: ticket
    title: Static
    column_property: status
    filters:
      - {property: status, operator: "!=", value: done}
    columns: [{value: open}, {value: done}]
    card: {title: title}
`,
		entities: []testEntity{
			ent("TKT-1", "ticket", "title", "one", "status", "open"),
			ent("TKT-2", "ticket", "title", "two", "status", "open"),
			ent("TKT-3", "ticket", "title", "three", "status", "done"),
		},
	}).handler

	ids := func(path string) []string {
		t.Helper()
		var out []string
		for _, b := range withoutInputs(decodePage(t, halyardPage(h, path, navCaps)).Blocks) {
			out = append(out, b.ID)
		}
		slices.Sort(out)
		return out
	}
	for path, want := range map[string][]string{
		"/list/cond":     {"TKT-3"},
		"/list/static":   {"TKT-1", "TKT-2"},
		"/kanban/cond":   {"TKT-3"},
		"/kanban/static": {"TKT-1", "TKT-2"},
	} {
		if got := ids(path); !slices.Equal(got, want) {
			t.Errorf("%s rows = %v, want %v", path, got, want)
		}
	}
}

// The shell's home is where the user's first space opens: its `home:`,
// else its first navigation entry, else the dashboard. The home is a page
// the UI builds.
func TestLocalNav_ShellHomeFollowsSpace(t *testing.T) {
	const views = `app:
  name: Test App
lists:
  open:
    entity_type: ticket
    title: Open tickets
    columns:
      - property: title
kanbans:
  board:
    entity_type: ticket
    title: Board
    column_property: status
    columns:
      - value: open
      - value: done
    card:
      title: title
`
	cases := []struct{ name, spaces, want string }{
		{"home", `spaces:
  - id: work
    label: Work
    home: {list: open}
    navigation:
      - label: Board
        kanban: board
  - id: other
    label: Other
`, "/s/work/list/open"},
		{"first entry", `spaces:
  - id: work
    label: Work
    navigation:
      - label: Board
        kanban: board
`, "/s/work/kanban/board"},
		{"dashboard", `spaces:
  - id: work
    label: Work
`, "/s/work/dashboard"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := openProject(t, fixture{dataEntry: views + c.spaces,
				entities: []testEntity{ent("TKT-1", "ticket", "title", "one", "status", "open")}}).handler
			rec := serveGet(h, halyardui.Prefix+"/shell")
			var s halyard.Shell
			if err := json.Unmarshal(rec.Body.Bytes(), &s); rec.Code != http.StatusOK || err != nil {
				t.Fatalf("shell = %d %s", rec.Code, rec.Body)
			}
			if s.Home != c.want || s.Menu != "/s/work/_side" {
				t.Fatalf("shell home %q menu %q, want %q and the work side page", s.Home, s.Menu, c.want)
			}
			decodePage(t, halyardPage(h, s.Home, navCaps))
		})
	}
}

// A menu entry for a replacement opens the view it replaces, through its
// query. The screen has no page of its own.
func TestLocalNav_MenuOpensTheReplacedView(t *testing.T) {
	h := openProject(t, fixture{
		dataEntry: navDataEntry + `queries:
  mine: {entity_type: ticket, filters: [{property: title, operator: "=", value: two}]}
ui:
  sail:
    version: 1
    screens: {swapped: {title: Swapped, replaces: "list:open", show: {query: mine}}}
    menu: [{screen: swapped, label: Swapped tickets}]
`,
		entities: []testEntity{
			ent("TKT-1", "ticket", "title", "one", "status", "open"),
			ent("TKT-2", "ticket", "title", "two", "status", "open"),
		},
	}).handler
	side := halyardPage(h, "/_side", navCaps).Body.String()
	if !strings.Contains(side, "Swapped tickets") || strings.Contains(side, "/screen/swapped") {
		t.Errorf("side page = %s", side)
	}
	if rows := withoutInputs(decodePage(t, halyardPage(h, "/list/open", navCaps)).Blocks); len(rows) != 1 || rows[0].ID != "TKT-2" {
		t.Errorf("rows = %+v, want the one of the query", rows)
	}
	if rec := halyardPage(h, "/screen/swapped", navCaps); rec.Code != http.StatusNotFound {
		t.Errorf("/screen/swapped = %d", rec.Code)
	}
}
