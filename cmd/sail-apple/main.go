//go:build sailapple && sqlite

// Command sail-apple builds a C archive. The app supplies only private
// Application Support paths. The local handler never opens a listening socket.
package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"github.com/Sourcehaven-BV/rela-sail/internal/localproject"
	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	"github.com/Sourcehaven-BV/rela/pkg/replica"
)

func main() {}

const schema = `version: "1.0"
entities:
  note:
    label: Note
    id_type: manual
    properties:
      title: {type: string, required: true}
      text: {type: string}
      archive: {type: string}
      checkpoint: {type: string}
`
const app = `app:
  name: Personal
lists:
  notes:
    title: Notes
    entity_type: note
    columns:
      - property: title
`

func open(dir string) (*localproject.Project, error) {
	path := filepath.Join(dir, "Personal.rela")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err = os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		tmp, err := os.MkdirTemp(dir, "setup-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		for name, data := range map[string]string{"app.yaml": app, "schema.yaml": schema} {
			if err = os.WriteFile(filepath.Join(tmp, name), []byte(data), 0600); err != nil {
				return nil, err
			}
		}
		doc := filepath.Join(tmp, "Personal.rela")
		if err = localbackend.NewDocument(context.Background(), tmp, doc); err != nil {
			return nil, err
		}
		if err = os.Rename(doc, path); err != nil {
			return nil, err
		}
	}
	return localproject.Open(context.Background(), path)
}

type note struct {
	ID      string         `json:"id"`
	Fields  replica.Fields `json:"fields"`
	State   replica.State  `json:"state"`
	Pending bool           `json:"pending"`
}

type command struct {
	Op       string         `json:"op"`
	Path     string         `json:"path"`
	ID       string         `json:"id"`
	Fields   replica.Fields `json:"fields"`
	Expected replica.Fields `json:"expected"`
	Token    string         `json:"token"`
	Previous string         `json:"previous"`
	Remote   []string       `json:"remote"`
}
type response struct {
	Notes []note `json:"notes,omitempty"`
	Error string `json:"error,omitempty"`
}

var validID = regexp.MustCompile("^[A-F0-9]{32}$")

var errMissing = errors.New("note not found")

func request(p *localproject.Project, method, path string, body, output any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	r := httptest.NewRequest(method, "/api/v1/notes"+path, &buf)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r)
	if w.Code == http.StatusNotFound && method == "GET" {
		return errMissing
	}
	if w.Code < 200 || w.Code >= 300 {
		return fmt.Errorf("local %s: %d %s", method, w.Code, w.Body.String())
	}
	if output != nil {
		return json.Unmarshal(w.Body.Bytes(), output)
	}
	return nil
}

func decodeNote(row v1.Entity) (note, error) {
	n := note{ID: row.ID, Fields: replica.Fields{}}
	for _, k := range []string{"title", "text", "archive"} {
		n.Fields[k], _ = row.Properties[k].(string)
	}
	if raw, _ := row.Properties["checkpoint"].(string); raw != "" {
		if err := json.Unmarshal([]byte(raw), &n.State); err != nil {
			return note{}, err
		}
	}
	n.Pending = n.State.Pending(n.Fields)

	return n, nil
}

func read(p *localproject.Project, id string) (note, error) {
	var row v1.Entity
	if err := request(p, "GET", "/"+id, nil, &row); err != nil {
		return note{}, err
	}
	return decodeNote(row)
}

func list(p *localproject.Project) ([]note, error) {
	var notes []note
	for page := 1; ; page++ {
		var rows v1.ListResponse
		if err := request(p, "GET", fmt.Sprintf("?page=%d&per_page=100", page), nil, &rows); err != nil {
			return nil, err
		}
		for _, row := range rows.Data {
			n, err := decodeNote(row)
			if err != nil {
				return nil, err
			}
			notes = append(notes, n)
		}
		if !rows.Meta.HasMore {
			return notes, nil
		}
	}
}

func apply(p *localproject.Project, c command) error {
	if !validID.MatchString(c.ID) {
		return errors.New("invalid note id")
	}
	n, err := read(p, c.ID)
	create := errors.Is(err, errMissing)
	if create {
		n = note{ID: c.ID}
		err = nil
	} else if err != nil {
		return err
	}
	if c.Op != "resolve" {
		_, ok := c.Fields["text"]
		if len(c.Fields) != 3 || !ok || c.Fields["title"] == "" || (c.Fields["archive"] != "yes" && c.Fields["archive"] != "no") {
			return errors.New("invalid note fields")
		}
	}
	switch c.Op {
	case "save":
		if !maps.Equal(c.Expected, n.Fields) || len(n.State.Conflicts) > 0 {
			return errors.New("note changed while editing; save a copy")
		}
		n.Fields = c.Fields
	case "receive":
		n.Fields, n.State, err = n.State.Receive(n.Fields, c.Fields, c.Token)
	case "ack":
		if create {
			return errors.New("unknown note")
		}
		n.State, err = n.State.Acknowledge(c.Previous, c.Fields, c.Token)
	case "resolve":
		n.Fields, n.State, err = n.State.Resolve(n.Fields, c.Token, c.Remote)
	default:
		return errors.New("unknown operation")
	}
	if err != nil {
		return err
	}
	raw, err := json.Marshal(n.State)
	if err != nil {
		return err
	}
	props := maps.Clone(n.Fields)
	props["checkpoint"] = string(raw)
	body := map[string]any{"properties": props}
	if create {
		body["id"] = c.ID
		return request(p, "POST", "", body, nil)
	}
	return request(p, "PATCH", "/"+n.ID, body, nil)
}

var mu sync.Mutex
var project *localproject.Project

func run(c command) ([]note, error) {
	mu.Lock()
	defer mu.Unlock()
	if c.Op == "open" || c.Op == "close" {
		if project != nil {
			err := project.Close()
			project = nil
			if err != nil {
				return nil, err
			}
		}
		if c.Op == "close" {
			return nil, nil
		}
		var err error
		project, err = open(c.Path)
		if err != nil {
			return nil, err
		}
	} else if project == nil {
		return nil, errors.New("workspace closed")
	} else if c.Op != "list" {
		if err := apply(project, c); err != nil {
			return nil, err
		}
		updated, err := read(project, c.ID)
		if err != nil {
			return nil, err
		}
		return []note{updated}, nil
	}
	return list(project)
}

//export SailCall
func SailCall(input *C.char) *C.char {
	var cmd command
	var out response
	err := json.Unmarshal([]byte(C.GoString(input)), &cmd)
	if err == nil {
		out.Notes, err = run(cmd)
	}
	if err != nil {
		out.Error = err.Error()
	}
	data, _ := json.Marshal(out)
	return C.CString(string(data))
}
