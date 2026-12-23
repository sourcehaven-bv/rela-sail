//go:build desktop

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type recent struct {
	Path    string
	Preview bool
}

func (r recent) Name() string { return filepath.Base(r.Path) }

func (d *desktop) loadRecent() {
	if dir, err := os.UserConfigDir(); err == nil {
		d.history = filepath.Join(dir, "Sail Desktop", "recent.json")
		if b, err := os.ReadFile(d.history); err == nil {
			var items []recent
			if json.Unmarshal(b, &items) == nil {
				d.recent = items[:min(6, len(items))]
			}
		}
	}
}

// Called with d.mu held. Only the local welcome screen sees the names.
func (d *desktop) remember(path string, preview bool) {
	abs, err := filepath.Abs(path)
	if err != nil || d.history == "" {
		return
	}
	items := []recent{{abs, preview}}
	for _, prev := range d.recent {
		if prev.Path != abs && len(items) < 6 {
			items = append(items, prev)
		}
	}
	d.recent = items
	b, err := json.Marshal(items)
	if err != nil || os.MkdirAll(filepath.Dir(d.history), 0700) != nil {
		return
	}
	_ = os.WriteFile(d.history, b, 0600)
}
