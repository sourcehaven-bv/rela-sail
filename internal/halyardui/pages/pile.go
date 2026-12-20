package pages

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
)

// The pile page (S11): /pile/<id> as a `table@1` page over
// GET /_piles/<id>. The SPA shows a pile in a flyout; here it is a screen
// the side page opens. Rows open their entity; remove and mark read are
// row actions, mark all read a page action. The page watches the pile's
// own path; a pile write wakes it through the piles service.

// pileName resolves a `pile:` sidebar entry, which names a pile by its key
// or name, to the pile's id among the user's piles. An id resolves to
// itself.
func pileID(ctx context.Context, api API, ref string) (string, error) {
	pl, err := getJSON[v1.PileList](ctx, api, "/api/v1/_piles")
	if err != nil {
		return "", err
	}
	for _, p := range pl.Piles {
		if p.ID == ref || (p.Key != "" && p.Key == ref) {
			return p.ID, nil
		}
	}
	for _, p := range pl.Piles {
		if strings.EqualFold(p.Name, ref) {
			return p.ID, nil
		}
	}
	return ref, nil
}

func buildPile(ctx context.Context, in Input) (Built, error) {
	t := in.Target
	id, err := pileID(ctx, in.API, in.Args["id"])
	if err != nil {
		return Built{}, ReadError(err)
	}
	pile, err := getJSON[v1.Pile](ctx, in.API, apiPath(worldOnly(t.Read.World), "_piles", id))
	if err != nil {
		return Built{}, ReadError(err)
	}
	live := []uihost.LiveSub{{Key: "pile", Path: apiPath(worldOnly(t.Read.World), "_piles", id)}}
	title := orStr(pile.Name, T(ctx, "Pile"))
	if len(pile.Items) == 0 {
		label, text := T(ctx, "This pile is empty."), ""
		if pile.ReadState {
			label, text = T(ctx, "You're all caught up"), T(ctx, "New notifications will appear here.")
		} else if !pile.Locked {
			text = T(ctx, "Use Add to pile in an item's action menu to save it here.")
		}
		p := &halyard.Page{Title: title, Blocks: []halyard.Block{viewText("empty:pile", label, text)}}
		return Built{Page: withPanel(p, t), Live: live}, nil
	}
	p := &halyard.Page{Title: title, Lens: vocab.TypeTableV1, Blocks: []halyard.Block{},
		Props: vocab.TableV1{Columns: []vocab.Column{
			{Field: "title", Label: T(ctx, "Title")}, {Field: "type", Label: T(ctx, "Type")}, {Field: "added", Label: T(ctx, "Added")},
		}}.Encode()}
	items := map[string]string{} // block id to pile item id
	unread := false
	for _, it := range pile.Items {
		tone := ""
		if pile.ReadState && !it.Read {
			tone, unread = vocab.ToneActive, true
		}
		row := rec{Key: it.ID, Tone: tone, Text: it.Reason, Fields: []baseline.Field{
			{Field: "title", Label: T(ctx, "Title"), Value: recordTitle(ctx, it.Title, it.ID)},
			{Field: "type", Label: T(ctx, "Type"), Value: it.Type},
			{Field: "added", Label: T(ctx, "Added"), Value: it.Added},
		}}
		address := it.ID
		if it.Face != "" {
			address = it.Address
		}
		bid := it.Type + "/" + address
		items[bid] = it.Address
		cls := "item"
		if pile.ReadState && !it.Read {
			cls = "unread"
		}
		if pile.Locked {
			cls = ""
		}
		p.Blocks = append(p.Blocks, halyard.Block{ID: bid, Type: vocab.TypeRecordV1, Label: recordTitle(ctx, it.Title, it.ID),
			Props: row.props(), Decor: row.decor(), Class: cls})
		if it.Type != "" {
			p.Actions = append(p.Actions, inPanel(navAction("open:"+bid, T(ctx, "Open"), bid, inSpace(t.Space, entityHref(it.Type, address)))))
		}
	}
	if !pile.Locked {
		p.Classes = map[string]halyard.Class{"item": {Actions: []string{"remove"}}}
		p.Actions = append(p.Actions, halyard.Action{ID: "remove", Label: T(ctx, "Remove from pile"), Weight: "decline", Kind: halyard.KindSubmit,
			Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{Selector: map[string]string{"type": vocab.TypeRecordV1}}}})
		if pile.ReadState {
			p.Classes["unread"] = halyard.Class{Actions: []string{"remove", "read"}}
			p.Actions = append(p.Actions, halyard.Action{ID: "read", Label: T(ctx, "Mark read"), Kind: halyard.KindSubmit,
				Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{Selector: map[string]string{"class": "unread"}}}})
		}
	}
	canMove := pile.Movable && !pile.Locked && pile.Key == "" && len(pile.Items) > 1 && t.Read.AsOf == "" && t.Read.World == ""
	if canMove {
		for id, c := range p.Classes {
			c.Drop = []string{"rows"}
			p.Classes[id] = c
		}
		p.Markup = append(p.Markup, halyard.Markup{ID: "rows", Kind: vocab.TypeGroupV1, Label: p.Title, Start: p.Blocks[0].ID, End: p.Blocks[len(p.Blocks)-1].ID, Props: vocab.GroupV1{Count: int64(len(p.Blocks))}.Encode()})
		p.Actions = append(p.Actions, halyard.Action{ID: "move", Label: T(ctx, "Move"), Kind: halyard.KindSubmit, Props: map[string]any{"order": "manual"}, Scope: halyard.Scope{Level: halyard.LevelGesture, Gesture: halyard.GestureDrop, Target: &halyard.Target{ID: "rows"}}})
	}
	if pile.ReadState && unread {
		p.Actions = append(p.Actions, halyard.Action{ID: "read-all", Label: T(ctx, "Mark all read"), Kind: halyard.KindSubmit,
			Scope: halyard.Scope{Level: halyard.LevelPage}})
	}
	submit := func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		var path string
		var body any
		switch a.ID {
		case "move":
			addr, ok := items[s.Subject]
			if !canMove || !ok || s.Target != "rows" || len(s.Subjects) > 0 {
				return unknownSubject(langOf(ctx), s.Subject), nil
			}
			before, _ := s.Values["before"].(string)
			toEnd := before == ""
			if toEnd {
				before = p.Blocks[len(p.Blocks)-1].ID
			}
			if before == s.Subject {
				return Stored(s.Subject, nil), nil
			}
			other, ok := items[before]
			if !ok {
				return invalidPosition(ctx, s.Subject), nil
			}
			path = apiPath(nil, "_piles", id, "items", "_move")
			move := v1.PileMoveRequest{Item: addr}
			if toEnd {
				move.After = other
			} else {
				move.Before = other
			}
			body = move
		case "read-all":
			path = apiPath(nil, "_piles", id, "_read_all")
		case "remove", "read":
			addr, ok := items[s.Subject]
			if !ok {
				return unknownSubject(langOf(ctx), s.Subject), nil
			}
			op := "_remove"
			if a.ID == "read" {
				op = "_read"
			}
			path, body = apiPath(nil, "_piles", id, "items", op), v1.PileItemsRequest{Items: []string{addr}}
		default:
			return unknownSubject(langOf(ctx), s.Subject), nil
		}
		if err := in.API.Do(ctx, http.MethodPost, path, body, nil); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		return Stored(s.Subject, nil), nil
	}
	return Built{Page: withPanel(p, t), Submit: submit, Live: live}, nil
}

// loadPiles reads the reader's unlocked piles for the list's bulk "Add to
// stack" action. A failed pile read leaves the action out; the list still
// shows.
func (lb *listBuild) loadPiles(ctx context.Context) {
	if len(lb.res.Data) == 0 {
		return
	}
	if side, err := getJSON[v1.SidebarResponse](ctx, lb.in.API, sidebarPath(lb.in.Target.Space)); err == nil && (!side.PilesAvailable || !side.ListButtons.AddToPile) {
		return
	}
	lb.pileIn = stackInput(ctx, lb.in.API)
}

// A declared notification pile may coexist with a legacy personal pile
// of the same name. Neither is a manual destination. Keep the old pile
// intact so its contents remain available by ID.
func pileChoices(ctx context.Context, api API) []choice {
	pl, err := getJSON[v1.PileList](ctx, api, "/api/v1/_piles")
	if err != nil {
		return nil
	}
	notifications := make(map[string]bool)
	for _, p := range pl.Piles {
		if p.Locked && p.ReadState && p.Name != "" {
			notifications[strings.ToLower(p.Name)] = true
		}
	}
	var choices []choice
	for _, p := range pl.Piles {
		if !p.Locked && !notifications[strings.ToLower(p.Name)] {
			choices = append(choices, choice{Value: p.ID, Label: orStr(p.Name, p.ID)})
		}
	}
	return choices
}

func stackInput(ctx context.Context, api API) *formInput {
	in := formInput{Name: "pile", Label: T(ctx, "Stack"), Type: "choice", Choices: pileChoices(ctx, api)}
	if len(in.Choices) == 0 {
		return nil
	}
	in.Value = in.Choices[0].Value
	return &in
}

// pileAction is the bulk "Add to stack" action, nil without piles.
func (lb *listBuild) pileAction(sel *halyard.Target) *halyard.Action {
	return stackAction(lb.in, lb.pileIn, sel)
}

func stackAction(in Input, input *formInput, sel *halyard.Target) *halyard.Action {
	if input == nil {
		return nil
	}
	a := withForm(halyard.Action{ID: "pile", Label: T(in, "Add to stack"), Kind: halyard.KindSubmit,
		Scope: halyard.Scope{Level: halyard.LevelBlock, Target: sel}, Many: true}, *input)
	return &a
}

// pileAdd puts rows ids on the pile the submit names.
func (ls *listSubmit) pileAdd(ctx context.Context, ids []string, values map[string]any, subject string) (*halyard.Outcome, error) {
	pile, _ := values["pile"].(string)
	if ls.pileIn == nil || !slices.ContainsFunc(ls.pileIn.Choices, func(c choice) bool { return c.Value == pile }) {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Subject: subject, Detail: T(ctx, "Choose a stack.")}), nil
	}
	addrs := make([]string, 0, len(ids))
	for _, id := range ids {
		addrs = append(addrs, ls.addrOf(id))
	}
	if err := ls.api.Do(ctx, http.MethodPost, apiPath(nil, "_piles", pile, "items"), v1.PileItemsRequest{Items: addrs}, nil); err != nil {
		return WriteOutcome(langOf(ctx), subject, err)
	}
	return &halyard.Outcome{Outcome: halyard.Stored}, nil
}
