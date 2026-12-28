//go:build sailapple && sqlite

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/Sourcehaven-BV/rela-sail/internal/localproject"
	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/replica"
)

const syncTag = "sync/cloudkit"

// The entity patch and TagCurrent are separate transactions. Anchor identifies
// the exact fields to pin. After an interrupted patch we can finish tagging
// only if the live fields still match, never by assuming dirty data is clean.
type checkpoint struct {
	Anchor    string         `json:"anchor,omitempty"`
	Token     string         `json:"token,omitempty"`
	Conflicts []string       `json:"conflicts,omitempty"`
	Delta     replica.Fields `json:"delta,omitempty"`
	Legacy    replica.Fields `json:"base,omitempty"`
}

func fieldsOf[V any](props map[string]V) replica.Fields {
	fields := replica.Fields{}
	for _, k := range []string{"title", "text", "archive"} {
		fields[k], _ = any(props[k]).(string)
	}
	return fields
}

func fingerprint(fields replica.Fields) string {
	data, _ := json.Marshal(fields) // string map; JSON sorts keys
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func encodeCheckpoint(n note) (string, error) {
	var cp checkpoint
	if n.State.Revision != "" {
		cp = checkpoint{Anchor: fingerprint(n.Fields), Token: n.State.Revision, Conflicts: n.State.Conflicts, Delta: replica.Fields{}}
		// A concurrent edit, partial merge or unresolved conflict can leave a
		// remote value that never existed in any local revision.
		for k, v := range n.State.Base {
			if n.Fields[k] != v {
				cp.Delta[k] = v
			}
		}
	}
	raw, err := json.Marshal(cp)
	return string(raw), err
}

func decodeNote(p *localproject.Project, row v1.Entity) (note, error) {
	if !validID.MatchString(row.ID) {
		return note{}, errors.New("invalid note id")
	}
	n := note{ID: row.ID, Fields: fieldsOf(row.Properties)}
	raw, _ := row.Properties["checkpoint"].(string)
	var cp checkpoint
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &cp); err != nil {
			return note{}, err
		}
	}
	if cp.Legacy != nil {
		if cp.Token == "" || len(cp.Legacy) != len(n.Fields) {
			return note{}, errors.New("invalid legacy sync checkpoint")
		}
		for key := range n.Fields {
			if _, ok := cp.Legacy[key]; !ok {
				return note{}, errors.New("incomplete legacy sync checkpoint")
			}
		}
		n.State = replica.State{Base: cp.Legacy, Revision: cp.Token, Conflicts: cp.Conflicts}
		compact, err := encodeCheckpoint(n)
		if err != nil {
			return note{}, err
		}
		if err = request(p, http.MethodPatch, "/"+row.ID, map[string]any{"properties": map[string]string{"checkpoint": compact}}, nil); err != nil {
			return note{}, err
		}
		return read(p, row.ID)
	}
	if cp.Token != "" {
		ctx := context.Background()
		props, err := p.History().VersionByTag(ctx, row.ID, syncTag)
		if err != nil {
			return note{}, err
		}
		base := fieldsOf(props)
		if props == nil || fingerprint(base) != cp.Anchor {
			if fingerprint(n.Fields) != cp.Anchor {
				return note{}, errors.New("missing or changed sync history for note " + row.ID)
			}
			if err = p.History().TagCurrent(ctx, row.ID, syncTag, n.Fields); err != nil {
				return note{}, err
			}
			base = fieldsOf(row.Properties)
		}
		for k, v := range cp.Delta {
			if _, ok := base[k]; !ok {
				return note{}, errors.New("unknown sync field")
			}
			base[k] = v
		}
		n.State = replica.State{Base: base, Revision: cp.Token, Conflicts: cp.Conflicts}
	} else if cp.Anchor != "" || len(cp.Conflicts) > 0 || len(cp.Delta) > 0 {
		return note{}, errors.New("missing sync token")
	}
	n.Pending = n.State.Pending(n.Fields)
	return n, nil
}
