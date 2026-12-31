//go:build sailapple && sqlite

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
	"github.com/Sourcehaven-BV/rela/pkg/replica"
)

// Property values are JSON, so null, false, zero, empty and absent stay distinct.
// The local version is never sent to another device.
type address struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	To   string `json:"to,omitempty"`
}
type syncChange struct {
	address
	Fields replica.Fields `json:"fields,omitempty"` // nil is a tombstone
}
type record struct {
	Name  string     `json:"name"`
	Token string     `json:"token,omitempty"`
	Data  syncChange `json:"data"`
}
type conflict struct {
	Title   string            `json:"title,omitempty"`
	Labels  map[string]string `json:"labels,omitempty"`
	Name    string            `json:"name"`
	Token   string            `json:"token"`
	Version string            `json:"version"`
	Local   syncChange        `json:"local"`
	Remote  syncChange        `json:"remote"`
	Keys    []string          `json:"keys"`
}
type syncRequest struct {
	Op       string
	Shape    string
	Records  []record
	Previous string
	Choice   *conflict
	Keys     []string
}
type syncResult struct {
	Shape     string     `json:"shape"`
	Pending   []record   `json:"pending"`
	Conflicts []conflict `json:"conflicts"`
}
type anchor struct {
	address
	Token    string
	Hashes   replica.Fields
	Conflict *conflict `json:",omitempty"`
}
type ledger struct {
	Shape   string
	Entries map[string]anchor
}
type localRow struct {
	syncChange
	version string
}

func (a address) name() string {
	return fingerprint(replica.Fields{"id": a.ID, "type": a.Type, "to": a.To})
}

func fingerprint(fields replica.Fields) string {
	data, _ := json.Marshal(fields) // string map; JSON sorts keys
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func snapshotRow(r relaapp.ReplicaRow) (localRow, error) {
	row := localRow{syncChange: syncChange{address: address{r.ID, r.Type, r.To}, Fields: replica.Fields{}}, version: r.Version}
	for key, v := range r.Properties {
		b, err := json.Marshal(v)
		if err != nil {
			return localRow{}, err
		}
		row.Fields["p:"+key] = string(b)
	}
	body, _ := json.Marshal(r.Content)
	row.Fields["body"] = string(body)
	return row, nil
}

func (c syncChange) row(version string) (relaapp.ReplicaRow, error) {
	r := relaapp.ReplicaRow{ID: c.ID, Type: c.Type, To: c.To, Version: version, Properties: map[string]json.RawMessage{}}
	if c.Fields == nil {
		return r, nil
	}
	if c.ID == "" || c.Type == "" || !strings.HasPrefix(c.Fields["body"], "\"") || json.Unmarshal([]byte(c.Fields["body"]), &r.Content) != nil {
		return r, errors.New("invalid record body")
	}
	for k, v := range c.Fields {
		if k == "body" {
			continue
		}
		var value json.RawMessage
		if !strings.HasPrefix(k, "p:") || len(k) == 2 || json.Unmarshal([]byte(v), &value) != nil {
			return r, errors.New("invalid property")
		}
		r.Properties[k[2:]] = value
	}
	return r, nil
}

// Persist digests, not copies of record values. Only unresolved choices need
// actual values. A provider token is opaque and belongs to one app and row.
func digests(fields replica.Fields) replica.Fields {
	if fields == nil {
		return nil
	}
	h := replica.Fields{}
	for k, v := range fields {
		h[k] = fingerprint(replica.Fields{k: v})
	}
	return h
}

func mergeRow(a anchor, local localRow, in record) (syncChange, *conflict, error) {
	remote := in.Data
	result := local.syncChange
	left, right := digests(local.Fields), digests(remote.Fields)
	var keys []string
	switch {
	case maps.Equal(left, right):
		return remote, nil, nil
	case a.Conflict != nil && slices.Contains(a.Conflict.Keys, "record"):
		keys = []string{"record"}
	case a.Conflict == nil && maps.Equal(left, a.Hashes) && (a.Token != "" || local.Fields == nil):
		return remote, nil, nil
	case a.Conflict == nil && a.Token != "" && maps.Equal(right, a.Hashes):
		return result, nil, nil
	case left == nil || right == nil || a.Hashes == nil:
		keys = []string{"record"}
	default:
		// Project the union onto a fixed set for rela's three-way merger.
		base := maps.Clone(a.Hashes)
		for _, fields := range []replica.Fields{base, left, right} {
			for k := range fields {
				for _, m := range []replica.Fields{base, left, right} {
					if _, exists := m[k]; !exists {
						m[k] = ""
					}
				}
			}
		}
		state := replica.State{Base: base, Revision: a.Token}
		if a.Conflict != nil {
			state.Conflicts = a.Conflict.Keys
		}
		merged, next, err := state.Receive(left, right, in.Token)
		if err != nil {
			return syncChange{}, nil, err
		}
		keys = next.Conflicts
		result.Fields = maps.Clone(local.Fields)
		for k, h := range merged {
			if h == "" {
				delete(result.Fields, k)
			} else if h == right[k] {
				result.Fields[k] = remote.Fields[k]
			}
		}
	}
	if len(keys) == 0 {
		return result, nil, nil
	}
	return result, &conflict{Name: in.Name, Token: in.Token, Local: result, Remote: remote, Keys: keys}, nil
}

func readLedger(file, shape string) (ledger, error) {
	l := ledger{Shape: shape, Entries: map[string]anchor{}}
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return l, err
	}
	if err = json.Unmarshal(b, &l); err != nil {
		return l, err
	}
	if l.Shape != shape || l.Entries == nil {
		return l, errors.New("the app structure changed; sync paused")
	}
	return l, nil
}
func (l ledger) save(file string) error {
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".sync-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}

func graph(s documentSession) (string, map[string]localRow, error) {
	snapshot, err := s.project.Replica().ReplicaRows(context.Background())
	if err != nil {
		return "", nil, err
	}
	rows := map[string]localRow{}
	for _, e := range snapshot.Rows {
		r, err := snapshotRow(e)
		if err != nil {
			return "", nil, err
		}
		rows[r.name()] = r
	}
	return snapshot.Shape, rows, nil
}

func (s documentSession) writeRow(shape string, local localRow, target syncChange) error {
	if maps.Equal(local.Fields, target.Fields) {
		return nil
	}
	r, err := target.row(local.version)
	if err != nil {
		return err
	}
	return s.project.Replica().ApplyReplicaRow(context.Background(), shape, r, target.Fields == nil)
}

func resolveChoice(c syncRequest, a anchor, local localRow) (syncChange, error) {
	f := a.Conflict
	if f == nil || c.Choice.Token != a.Token || local.version != c.Choice.Version || !maps.Equal(c.Choice.Local.Fields, local.Fields) {
		return syncChange{}, errors.New("this record changed; review it again")
	}
	target := local.syncChange
	target.Fields = maps.Clone(local.Fields)
	if slices.Contains(f.Keys, "record") || local.Fields == nil || f.Local.Fields == nil {
		if slices.Contains(c.Keys, "record") {
			return f.Remote, nil
		}
		return target, nil
	}
	if target.Fields == nil {
		return syncChange{}, errors.New("this record was deleted; review it again")
	}
	for _, key := range c.Keys {
		if !slices.Contains(f.Keys, key) {
			return syncChange{}, errors.New("unknown conflicting field")
		}
		if v, ok := f.Remote.Fields[key]; ok {
			target.Fields[key] = v
		} else {
			delete(target.Fields, key)
		}
	}
	return target, nil
}

// Resolve presentation hints on demand. They never enter the sync ledger or
// participate in a merge, and a missing schema cannot block resolution.
func (s documentSession) describeConflicts(items []conflict) {
	if len(items) == 0 {
		return
	}
	response := httptest.NewRecorder()
	s.project.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/_schema", nil))
	var schema v1.Schema
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &schema) != nil {
		return
	}
	describeRows(items, schema)
}

func describeRows(items []conflict, schema v1.Schema) {
	for i := range items {
		f := &items[i]
		entity, ok := schema.Entities[f.Local.Type]
		if !ok || f.Local.To != "" {
			continue
		}
		for _, fields := range []replica.Fields{f.Local.Fields, f.Remote.Fields} {
			if raw := fields["p:"+entity.Primary]; raw != "" && json.Unmarshal([]byte(raw), &f.Title) == nil && f.Title != "" {
				break
			}
		}
		f.Labels = map[string]string{}
		for key, prop := range entity.Properties {
			if prop.Label != "" {
				f.Labels["p:"+key] = prop.Label
			}
		}
	}
}

func syncGraph(s documentSession, c syncRequest) (syncResult, error) {
	shape, rows, err := graph(s)
	out := syncResult{Shape: shape, Pending: []record{}, Conflicts: []conflict{}}
	if err != nil {
		return out, err
	}
	file := s.path + ".sync"
	l, err := readLedger(file, shape)
	if err != nil {
		return out, err
	}
	if c.Op != "status" && c.Shape != shape {
		return out, errors.New("different app structures; sync paused")
	}
	switch c.Op {
	case "status":
		for name, a := range l.Entries {
			if _, ok := rows[name]; !ok {
				rows[name] = localRow{syncChange: syncChange{address: a.address}}
			}
		}
		for _, name := range slices.Sorted(maps.Keys(rows)) {
			r, a := rows[name], l.Entries[name]
			if a.Conflict != nil {
				f := *a.Conflict
				f.Local = r.syncChange
				f.Version = r.version
				if r.Fields == nil || a.Conflict.Local.Fields == nil {
					f.Keys = []string{"record"}
				}
				out.Conflicts = append(out.Conflicts, f)
			} else if !maps.Equal(a.Hashes, digests(r.Fields)) {
				out.Pending = append(out.Pending, record{name, a.Token, r.syncChange})
			}
		}
		s.describeConflicts(out.Conflicts)
		return out, nil
	case "resolve":
		if c.Choice == nil {
			return out, errors.New("no choice")
		}
		name := c.Choice.Name
		a, r := l.Entries[name], rows[name]
		r.address = a.address
		target, err := resolveChoice(c, a, r)
		if err != nil {
			return out, err
		}
		if err = s.writeRow(shape, r, target); err != nil {
			return out, err
		}
		a.Conflict = nil
		l.Entries[name] = a
	case "receive", "ack":
		for _, in := range c.Records {
			if in.Token == "" || in.Name != in.Data.name() {
				return out, errors.New("invalid sync record identity")
			}
			if _, err = in.Data.row(""); err != nil {
				return out, err
			}
			a := l.Entries[in.Name]
			if a.Token == in.Token {
				continue
			}
			next := anchor{address: in.Data.address, Token: in.Token, Hashes: digests(in.Data.Fields)}
			if c.Op == "ack" {
				if a.Token != c.Previous || a.Conflict != nil {
					return out, errors.New("stale upload acknowledgement")
				}
			} else {
				r := rows[in.Name]
				r.address = in.Data.address
				target, f, mergeErr := mergeRow(a, r, in)
				if mergeErr != nil {
					return out, mergeErr
				}
				if err = s.writeRow(shape, r, target); err != nil {
					return out, fmt.Errorf("sync %s: %w", r.ID, err)
				}
				next.Conflict = f
			}
			l.Entries[in.Name] = next
		}
	default:
		return out, errors.New("unknown sync operation")
	}
	return out, l.save(file)
}
