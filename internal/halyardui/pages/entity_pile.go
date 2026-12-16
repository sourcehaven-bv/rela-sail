package pages

import (
	"context"
	"net/http"
	"strings"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// Add to pile (C-3): a page action that puts the entity on one of the
// user's piles, or on a new pile.

const (
	actPile = "pile"
	// newPile is the choice of the pile input that makes a new pile.
	newPile = "_new"
)

// pileAction is the add-to-pile page action. A failed read of the piles
// offers only a new pile.
func (ec *entityCtx) pileAction(ctx context.Context) halyard.Action {
	var choices []choice
	if pl, err := getJSON[v1.PileList](ctx, ec.in.API, "/api/v1/_piles"); err == nil {
		for _, p := range pl.Piles {
			if p.Locked {
				continue
			}
			choices = append(choices, choice{Value: p.ID, Label: orStr(p.Name, p.ID)})
		}
	}
	choices = append(choices, choice{Value: newPile, Label: T(ctx, "New pile")})
	return withForm(halyard.Action{ID: actPile, Label: T(ctx, "Add to pile"), Kind: halyard.KindSubmit,
		Scope: halyard.Scope{Level: halyard.LevelPage}},
		formInput{Name: "pile", Label: T(ctx, "Pile"), Type: "choice", Required: true, Choices: choices, Value: choices[0].Value},
		formInput{Name: "name", Label: T(ctx, "Name of the new pile"), Type: "text"})
}

// addToPile puts the entity on the chosen pile, or on a new pile.
func (ec *entityCtx) addToPile(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	pile, _ := s.Values["pile"].(string)
	items := []string{ec.writeAddr()}
	var err error
	switch pile {
	case "":
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/pile", Subject: s.Subject,
			Detail: T(ctx, "Pick a pile.")}), nil
	case newPile:
		name, _ := s.Values["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			name = ec.title()
		}
		err = ec.in.API.Do(ctx, http.MethodPost, apiPath(nil, "_piles"),
			v1.PileCreateRequest{Name: name, Items: items}, nil)
	default:
		err = ec.in.API.Do(ctx, http.MethodPost, apiPath(nil, "_piles", pile, "items"),
			v1.PileItemsRequest{Items: items}, nil)
	}
	if err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return Stored(s.Subject, nil), nil
}
