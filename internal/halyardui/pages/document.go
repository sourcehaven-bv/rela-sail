package pages

import (
	"context"
	"net/url"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
)

// The document page (S9) draws GET /api/v1/_documents/{name}[/{entity}]
// as an item@1: a record@1 and the body as text@1 Markdown. rela answers
// the Markdown its renderer composed (`format=markdown`). Clients never
// render raw HTML from Markdown and load no remote images (vocabulary
// section 12). Each export format is a download@1 link from the header
// to the body, with no block of its own.

// The page title names the document once; the header and the body carry no
// label of their own, so a client does not repeat it.
const (
	documentHeader = "header"
	documentBody   = "body"
)

func buildDocument(ctx context.Context, in Input) (Built, error) {
	if err := viewRequireConfig(in); err != nil {
		return Built{}, err
	}
	name, entity := in.Args["id"], in.Args["entity"]
	cfg, ok := in.Config.Documents[name]
	if !ok || (cfg.EntityType != "") != (entity != "") {
		return Built{}, server.ErrNotFound
	}
	title, _ := titled(in.Config.Documents, name)
	segs := []string{"_documents", name}
	if entity != "" {
		segs = append(segs, entity)
	}
	q := url.Values{"format": {"markdown"}}
	if in.Target.Query.Get("refresh") != "" {
		q.Set("refresh", "true")
	}
	var res v1.DocumentResponse
	if err := in.API.Do(ctx, "GET", viewAPIPath(q, in.Target.Read, segs...), nil, &res); err != nil {
		return Built{}, viewErrorf("document", err)
	}
	md := res.Markdown
	header := rec{}
	if entity != "" {
		header.Key = entity
	}
	if res.Cached {
		header.field("cache", T(ctx, "Cache"), T(ctx, "Cached"))
	}
	p := &halyard.Page{Title: title, Lens: vocab.TypeItemV1, Subject: documentHeader, Blocks: []halyard.Block{
		{ID: documentHeader, Type: vocab.TypeRecordV1, Props: header.props(), Decor: header.decor()},
		{ID: documentBody, Type: vocab.TypeTextV1, Props: vocab.TextV1{Text: md, Markdown: md}.Encode()},
	}}
	p.Actions = append(p.Actions, halyard.Action{Kind: halyard.KindOpen, ID: "refresh", Label: T(ctx, "Refresh"), Weight: "main", Scope: halyard.Scope{Level: halyard.LevelPage},
		To: viewPath(in.Target, url.Values{"refresh": {"1"}}, append([]string{"document"}, segs[1:]...)...)})
	if edit := cfg.Edit; edit != nil && entity != "" && in.Target.Read.AsOf == "" && documentEditable(ctx, in, cfg.EntityType, entity) {
		p.Actions = append(p.Actions, halyard.Action{ID: "edit", Label: orStr(edit.Label, T(ctx, "Edit")), Kind: halyard.KindOpen,
			Scope: halyard.Scope{Level: halyard.LevelPage}, Intent: "task", To: viewPath(in.Target, nil, "form", edit.Form, entity)})
	}
	if len(cfg.Command) == 0 && in.Target.Read.AsOf == "" {
		var transforms []struct {
			Name     string `json:"name"`
			Produces string `json:"produces"`
		}
		if err := in.API.Do(ctx, "GET", "/api/v1/_transforms", nil, &transforms); err == nil {
			for _, t := range transforms {
				dl := viewPath(Target{}, url.Values{"transform": {t.Name}}, append([]string{"download", "document"}, segs[1:]...)...)
				p.Links = append(p.Links, halyard.Link{ID: "dl:" + t.Name, Kind: vocab.TypeDownloadV1, Label: Tf(ctx, "Export as %s", t.Name),
					From: documentHeader, To: documentBody,
					Props: vocab.DownloadV1{Path: dl, Name: exportName(name, entity, t.Name)}.Encode()})
			}
		}
	}
	// The document's own path, without refresh: rela replays it as the
	// reader and wakes the page when the rendered document moved.
	live := []uihost.LiveSub{{Key: "document", Path: viewAPIPath(nil, in.Target.Read, segs...)}}
	return Built{Page: p, Live: live}, nil
}

// exportName is a file name stem for an export; the server's own name
// wins when the client keeps it.
func exportName(name, entity, transform string) string {
	stem := name
	if entity != "" {
		stem += "-" + entity
	}
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < 0x20 {
			return '-'
		}
		return r
	}, stem) + "." + transform
}

func documentEditable(ctx context.Context, in Input, typ, entity string) bool {
	schema, err := in.Reads.Schema(ctx)
	if err != nil || schema.Entities[typ].Plural == "" {
		return false
	}
	entry, err := in.Reads.Entity(ctx, schema.Entities[typ].Plural, entity, in.Target.Read)
	return err == nil && entry.Actions["update"]
}
