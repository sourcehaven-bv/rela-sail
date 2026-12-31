//go:build sailapple && sqlite

package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Sourcehaven-BV/rela-sail/internal/localproject"
	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
	"gopkg.in/yaml.v3"
)

type starter struct {
	Key         string    `yaml:"-" json:"key"`
	Order       int       `json:"-"`
	Symbol      string    `json:"symbol"`
	Accent      string    `json:"accent"`
	Description string    `json:"description"`
	Initial     []seedRow `json:"-"`
	Example     *struct {
		Label  string    `json:"label"`
		Detail string    `json:"detail"`
		Rows   []seedRow `json:"-"`
	} `json:"example,omitempty"`
}

type seedRow struct {
	ID, Type, To, Body string
	Properties         map[string]any
	Dates              map[string]int
}

func loadStarter(key string) (starter, error) {
	var spec starter
	if key == "" || strings.ContainsAny(key, "/\\.") {
		return spec, errors.New("unknown template")
	}
	data, err := templates.ReadFile("templates/" + key + "/starter.yaml")
	if err != nil {
		return spec, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	spec.Key = key
	err = decoder.Decode(&spec)
	return spec, err
}

func catalog() (documentReply, error) {
	dirs, err := templates.ReadDir("templates")
	if err != nil {
		return documentReply{}, err
	}
	var list []starter
	for _, dir := range dirs {
		spec, err := loadStarter(dir.Name())
		if err != nil {
			return documentReply{}, err
		}
		list = append(list, spec)
	}
	slices.SortStableFunc(list, func(a, b starter) int { return cmp.Compare(a.Order, b.Order) })
	data, err := json.Marshal(list)
	return documentReply{Data: data}, err
}

func createStarter(c documentCommand) error {
	spec, err := loadStarter(c.Template)
	if err != nil {
		return err
	}
	rows := spec.Initial
	if c.Example && spec.Example != nil {
		rows = append(rows, spec.Example.Rows...)
	}
	// A joining replica gets its initial graph from the existing zone.
	if c.Joining || len(rows) == 0 {
		return createDocument(c.Path, c.Template)
	}
	return seedDocument(c.Path, c.Template, rows, time.Now())
}

// Publish only after rela has validated the entire graph and closed SQLite.
// Linking the staged file fails if the destination already exists.
func seedDocument(path, key string, rows []seedRow, today time.Time) error {
	dir, err := os.MkdirTemp(filepath.Dir(path), "seed-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "App.rela")
	if err = createDocument(tmp, key); err != nil {
		return err
	}
	ctx := context.Background()
	p, err := localproject.Open(ctx, tmp)
	if err != nil {
		return err
	}
	writeErr := applySeed(ctx, p, rows, today)
	if err = errors.Join(writeErr, p.Close()); err != nil {
		return err
	}
	return os.Link(tmp, path)
}

func applySeed(ctx context.Context, p *localproject.Project, rows []seedRow, today time.Time) error {
	db := p.Replica()
	snapshot, err := db.ReplicaRows(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		row := relaapp.ReplicaRow{ID: r.ID, Type: r.Type, To: r.To, Content: r.Body, Properties: map[string]json.RawMessage{}}
		for k, v := range r.Properties {
			data, err := json.Marshal(v)
			if err != nil {
				return err
			}
			row.Properties[k] = data
		}
		for k, offset := range r.Dates {
			data, _ := json.Marshal(today.AddDate(0, 0, offset).Format(time.DateOnly))
			row.Properties[k] = data
		}
		if err := db.ApplyReplicaRow(ctx, snapshot.Shape, row, false); err != nil {
			return err
		}
	}
	return nil
}
