//go:build sailapple && sqlite

package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

type relationChange struct {
	Key     string `json:"key"`
	Target  string `json:"target"`
	Inverse string `json:"inverse"`
	Many    bool   `json:"many"`
}

func (d design) addRelation(c change) error {
	r := c.Relation
	if r == nil || !designKey.MatchString(r.Key) {
		return errors.New("use a lowercase relationship key, e.g. written_by")
	}
	if obj(obj(d.schema["entities"])[r.Target]) == nil {
		return errors.New("choose an existing target entity")
	}
	inverse := strings.TrimSpace(r.Inverse)
	if inverse == "" || len(inverse) > 100 {
		return errors.New("provide a short reverse label")
	}
	if d.schema["relations"] == nil {
		d.schema["relations"] = object{}
	}
	relations := obj(d.schema["relations"])
	if relations == nil {
		return errors.New("unsupported relationship configuration")
	}
	reverseKey := "inverse_" + r.Key
	for key, raw := range relations {
		id := obj(obj(raw)["inverse"])["id"]
		if key == r.Key || key == reverseKey || id == r.Key || id == reverseKey {
			return fmt.Errorf("relationship key %s is already in use", r.Key)
		}
	}
	definition := object{"from": []any{c.Entity}, "to": []any{r.Target}, "label": c.Label, "inverse": object{"id": reverseKey, "label": inverse}}
	if !r.Many {
		definition["max_outgoing"] = 1
	}
	found := false
	for _, raw := range obj(d.app["forms"]) {
		form := obj(raw)
		if form["entity_type"] != c.Entity {
			continue
		}
		found = true
		picker := object{"relation": r.Key, "target_type": r.Target, "direction": "outgoing", "label": c.Label}
		form["relations"] = append(seq(form["relations"]), picker)
	}
	if !found {
		return fmt.Errorf("%s needs a form to pick related records", c.Entity)
	}
	relations[r.Key] = definition
	return nil
}

// Project each endpoint into the designer response only, after config export.
func (d design) describeRelations() {
	entities := obj(d.schema["entities"])
	for key, raw := range obj(d.schema["relations"]) {
		rel := obj(raw)
		for _, side := range []string{"from", "to"} {
			label, other, limit := rel["label"], "to", "max_outgoing"
			if side == "to" {
				label, other, limit = obj(rel["inverse"])["label"], "from", "max_incoming"
			}
			for _, endpoint := range seq(rel[side]) {
				name, _ := endpoint.(string)
				if e := obj(entities[name]); e != nil {
					e["designer_relations"] = append(seq(e["designer_relations"]), object{"key": key, "label": label, "targets": seq(rel[other]), "incoming": side == "to", "many": rel[limit] != 1})
				}
			}
		}
	}
}

func (d design) linked(entity string) bool {
	for _, raw := range obj(d.schema["relations"]) {
		rel := obj(raw)
		if slices.Contains(seq(rel["from"]), any(entity)) || slices.Contains(seq(rel["to"]), any(entity)) {
			return true
		}
	}
	return false
}
