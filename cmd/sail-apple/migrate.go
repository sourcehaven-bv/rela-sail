//go:build sailapple && sqlite

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/Sourcehaven-BV/rela-sail/internal/localproject"
	"github.com/Sourcehaven-BV/rela/pkg/replica"
)

func legacyRow(id string, fields replica.Fields) syncChange {
	title, _ := json.Marshal(fields["title"])
	text, _ := json.Marshal(fields["text"])
	values := replica.Fields{"body": string(text), "p:title": string(title)}
	if fields["archive"] == "yes" {
		values["p:archived"] = "true"
	}
	return syncChange{address: address{ID: "NOT-" + id, Type: "note"}, Fields: values}
}

// Upgrade a private copy and publish the directory only after both the
// document and its merge state have closed successfully. Leave V1 untouched.
func migratePersonal(source, destination string) error {
	if _, err := os.Stat(filepath.Join(destination, "App.rela")); err == nil {
		return nil
	}
	parent := filepath.Dir(destination)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".upgrade-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err = copyDocument(source, filepath.Join(tmp, "Personal.rela")); err != nil {
		return err
	}
	old, err := open(tmp)
	if err != nil {
		return err
	}
	rows, err := list(old)
	if err = errors.Join(err, old.Close()); err != nil {
		return err
	}
	if err = os.Remove(filepath.Join(tmp, "Personal.rela")); err != nil {
		return err
	}
	path := filepath.Join(tmp, "App.rela")
	if err = createDocument(path, "notes"); err != nil {
		return err
	}
	p, err := localproject.Open(context.Background(), path)
	if err != nil {
		return err
	}
	err = importPersonal(documentSession{project: p, path: path}, rows)
	if err = errors.Join(err, p.Close()); err != nil {
		return err
	}
	return os.Rename(tmp, destination)
}

func importPersonal(s documentSession, rows []note) error {
	shape, _, err := graph(s)
	if err != nil {
		return err
	}
	l := ledger{Shape: shape, Entries: map[string]anchor{}}
	for _, n := range rows {
		row := legacyRow(n.ID, n.Fields)
		if err = s.writeRow(shape, localRow{}, row); err != nil {
			return err
		}
		if n.State.Revision == "" {
			continue
		}
		remote := legacyRow(n.ID, n.State.Base)
		a := anchor{address: row.address, Token: "legacy", Hashes: digests(remote.Fields)}
		if len(n.State.Conflicts) > 0 {
			f := &conflict{Name: row.name(), Token: a.Token, Local: row, Remote: remote}
			for _, k := range n.State.Conflicts {
				key := map[string]string{"title": "p:title", "archive": "p:archived", "text": "body"}[k]
				if key == "" {
					return errors.New("unknown conflict in personal notes")
				}
				f.Keys = append(f.Keys, key)
			}
			a.Conflict = f
		}
		l.Entries[row.name()] = a
	}
	return l.save(s.path + ".sync")
}
