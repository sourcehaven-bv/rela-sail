//go:build sqlite

// Import the same Markdown project the browser opens. Validate each route
// through the in-process API before starting any screenshot jobs.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"

	"github.com/Sourcehaven-BV/rela-sail/internal/localproject"
	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
)

type story struct{ Fixture, Route, ID, Expect string }

func main() {
	if len(os.Args) != 2 {
		log.Fatal("expected a gallery work directory")
	}
	root := os.Args[1]
	data, err := os.ReadFile(filepath.Join(root, "plan.json"))
	if err != nil {
		log.Fatal(err)
	}
	var plan []story
	if err = json.Unmarshal(data, &plan); err != nil {
		log.Fatal(err)
	}
	groups := map[string][]story{}
	for _, s := range plan {
		if filepath.Base(s.Fixture) != s.Fixture || !filepath.IsLocal(s.Fixture) || s.Fixture == "." {
			log.Fatal("invalid fixture")
		}
		groups[s.Fixture] = append(groups[s.Fixture], s)
	}
	for key, group := range groups {
		if err := pack(root, key, group); err != nil {
			log.Fatalf("%s: %v", key, err)
		}
	}
}

func pack(root, key string, group []story) error {
	ctx := context.Background()
	file := filepath.Join(root, key+".rela")
	if err := localbackend.NewDocument(ctx, filepath.Join(root, key), file); err != nil {
		return err
	}
	p, err := localproject.Open(ctx, file)
	if err != nil {
		return err
	}
	defer p.Close()
	for _, s := range group {
		w := httptest.NewRecorder()
		p.ServeHTTP(w, httptest.NewRequest("GET", "/api/halyard/page?path="+url.QueryEscape(s.Route), nil))
		var page struct{ Title string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Title == "" || (s.Expect != "" && s.Expect != page.Title) {
			return fmt.Errorf("%s returned %d, title %q, expected %q", s.ID, w.Code, page.Title, s.Expect)
		}
	}
	return nil
}
