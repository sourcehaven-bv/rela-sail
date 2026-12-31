//go:build sqlite

package designer

import (
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	h "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/server"
)

func (d Draft) properties(k string) object {
	return obj(obj(obj(d.result.schema["entities"])[k])["properties"])
}
func branches(v any) []any {
	if obj(v) != nil {
		return []any{v}
	}
	return seq(v)
}
func (d Draft) automationPage(p screen, x []string) (*h.Page, error) {
	flows := obj(d.result.flows["flows"])
	p.Title = "Automations"
	if len(x) == 1 {
		for _, key := range sortedKeys(flows) {
			f := obj(flows[key])
			p.row(label(f, key), fmt.Sprintf("%s · %d states", title(text(f["subject"])), len(obj(f["states"]))), studio("automation", "map", key))
		}
		p.row("New workflow", "Follow changes to a field", studio("automation", "flow"))
		p.group(0, "Workflows")
		start := len(p.Blocks)
		for _, key := range studioKeys(d.result.flows["triggers"]) {
			t := obj(obj(d.result.flows["triggers"])[key])
			p.row(title(key), compact(text(t["description"])), studio("automation", "rule", key))
		}
		p.row("New trigger", "When a value changes, update another field", studio("automation", "trigger"))
		p.group(start, "Triggers")
		p.row("Hooks", "", route("browse", "flows", "hooks"))
		return p.Page, nil
	}
	if x[1] == "flow" || x[1] == "trigger" {
		p.Title = "Choose a subject"
		if len(x) == 2 {
			for _, k := range d.result.options("entity") {
				p.row(title(k), "", studio("automation", x[1], k))
			}
			return p.Page, nil
		}
		props := d.properties(x[2])
		if props == nil || len(x) != 3 {
			return nil, server.ErrNotFound
		}
		// Prefer a field with a finite set of values for the first step.
		preferred := ""
		for _, name := range sortedKeys(props) {
			if field := obj(props[name]); field["list"] != true && len(d.result.values(field)) > 0 {
				preferred = name
				break
			}
		}
		fields := []input{nameInput("Review"), selectInput("field", "Watch field", sortedKeys(props), preferred)}
		if x[1] == "flow" {
			p.Title = "New workflow"
			var options []string
			var hints []string
			for _, prop := range sortedKeys(props) {
				m := obj(props[prop])
				if m["list"] == true {
					continue
				}
				values := d.result.values(m)
				if len(values) > 0 {
					options = append(options, prop)
					hints = append(hints, title(prop)+" · "+joinRoles(values))
				} else if m["type"] == "string" {
					options = append(options, prop)
				}
			}
			if len(options) == 0 {
				p.row("Add a choice field", "", "/design/field/"+x[2])
				return p.Page, nil
			}
			fields[1] = selectInput("field", "Watch field", options, preferred)
			if !p.apple {
				fields[1].Help = strings.Join(hints, " · ")
			}
			fields = append(fields, input{Name: "stages", Label: "Values in order", Type: "text", Help: "Start when a record is created. Each edit to the next value advances one step. The last value finishes the workflow.", Placeholder: "todo, in_progress, done", Required: true})
		} else {
			p.Title = "New trigger"
			target := ""
			for _, prop := range sortedKeys(props) {
				if prop != text(fields[1].Value) {
					target = prop
					break
				}
			}
			fields = append(fields, input{Name: "becomes", Label: "When it becomes", Type: "text", Required: true}, selectInput("target", "Set field", sortedKeys(props), target), input{Name: "value", Label: "To value", Type: "text", Required: true})
		}
		pages.EditorForm(p.Page, "Create", append(fields, keyInput()))
		return p.Page, nil
	}
	if len(x) < 3 {
		return nil, server.ErrNotFound
	}
	key := x[2]
	if x[1] == "rule" {
		t := obj(obj(d.result.flows["triggers"])[key])
		if t == nil {
			return nil, server.ErrNotFound
		}
		p.Title = title(key)
		p.row("When", fragment(t["on"]), route("browse", "flows", "triggers", key, "on"))
		for i, a := range seq(t["outputs"]) {
			p.row(fmt.Sprintf("Then · %d", i+1), fragment(a), route("browse", "flows", "triggers", key, "outputs", strconv.Itoa(i)))
		}
		p.row("Edit trigger", "", route("browse", "flows", "triggers", key))
		return p.Page, nil
	}
	flow := obj(flows[key])
	states := obj(flow["states"])
	initial := text(flow["initial"])
	if flow == nil {
		return nil, server.ErrNotFound
	}
	p.Title = label(flow, key)
	if x[1] == "map" {
		p.row("Walk through", "Follow a path without executing actions", studio("automation", "walk", key, initial))
		p.row("Start", compact(fragment(flow["start"])), route("browse", "flows", "flows", key))
		start := len(p.Blocks)
		// Traverse reachable states in event order, even for cyclic workflows.
		queue := []string{initial}
		seen := map[string]bool{}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			if seen[id] {
				continue
			}
			seen[id] = true
			state := obj(states[id])
			var links []string
			for _, section := range []string{"on", "after"} {
				for _, event := range studioKeys(state[section]) {
					for _, item := range branches(obj(state[section])[event]) {
						next := text(obj(item)["to"])
						if states[next] != nil {
							links = append(links, event+" → "+label(obj(states[next]), next))
							queue = append(queue, next)
						}
					}
				}
			}
			if state["final"] == true {
				links = append(links, "Finish")
			}
			p.row(label(state, id), strings.Join(links, " · "), studio("automation", "walk", key, id))
		}
		p.group(start, "States")
		p.row("All settings", "Start rules, timers, jobs and outputs", route("browse", "flows", "flows", key))
		return p.Page, nil
	}
	if len(x) != 4 || states[x[3]] == nil {
		return nil, server.ErrNotFound
	}
	id := x[3]
	state := obj(states[id])
	p.Title = label(state, id)
	switch x[1] {
	case "walk":
		if state["final"] == true {
			p.row("Finished", "Walk again", studio("automation", "walk", key, initial))
		}
		for _, k := range []string{"waiting_for", "form", "outputs", "job", "join"} {
			if state[k] != nil {
				p.row(title(k), fragment(state[k]), "")
			}
		}
		for _, section := range []string{"on", "after"} {
			for _, event := range studioKeys(state[section]) {
				for _, item := range branches(obj(state[section])[event]) {
					m := obj(item)
					next := text(m["to"])
					to := ""
					if states[next] != nil {
						to = studio("automation", "walk", key, next)
					}
					p.row(label(m, title(event))+" → "+label(obj(states[next]), next), fragment(m), to)
				}
			}
		}
		if state["final"] != true && obj(obj(state["on"])["change"]) != nil {
			p.row("Edit transition", "Condition and handoff", studio("automation", "transition", key, id))
		}
		p.row("Edit state", "", route("browse", "flows", "flows", key, "states", id))
		p.row("Workflow map", "", studio("automation", "map", key))
	case "transition":
		branch := obj(obj(state["on"])["change"])
		if branch == nil || state["final"] == true {
			return nil, server.ErrNotFound
		}
		fields := []input{selectInput("to", "Next state", sortedKeys(states), text(branch["to"])), {Name: "when", Label: "Condition", Type: "text", Value: text(branch["when"]), Help: "An edit must change a field used in the condition. Leave blank for a completed step only."}, {Name: "roles", Label: "Allowed roles", Type: "text", Value: joinRoles(branch["roles"]), Help: "Comma-separated names from the project ACL."}, {Name: "waiting", Label: "Wait for roles", Type: "text", Value: joinRoles(state["waiting_for"])}, {Name: "form", Label: "Step form", Type: "text", Value: text(state["form"])}}
		pages.EditorForm(p.Page, "Save transition", fields)
	default:
		return nil, server.ErrNotFound
	}
	return p.Page, nil
}
func joinRoles(v any) string {
	var parts []string
	for _, a := range seq(v) {
		parts = append(parts, text(a))
	}
	return strings.Join(parts, ", ")
}
func partsOf(v any) []string {
	return strings.FieldsFunc(text(v), func(r rune) bool { return r == ',' || r == ' ' || r == '\n' })
}
func (d Draft) automationEdit(x []string, v object) (string, []*Setting, error) {
	if x[1] == "transition" {
		path := []string{"flows", "flows", x[2], "states", x[3]}
		current, _ := d.result.resolve(path)
		state := maps.Clone(obj(current))
		on := maps.Clone(obj(state["on"]))
		branch := maps.Clone(obj(on["change"]))
		dest := text(v["to"])
		if _, ok := d.result.resolve([]string{"flows", "flows", x[2], "states", dest}); !ok {
			return "", nil, errors.New("choose an existing destination")
		}
		branch["to"] = dest
		for key, m := range map[string]object{"when": branch, "form": state} {
			delete(m, key)
			if s := strings.TrimSpace(text(v[key])); s != "" {
				m[key] = s
			}
		}
		delete(branch, "roles")
		delete(state, "waiting_for")
		if r := partsOf(v["roles"]); len(r) > 0 {
			branch["roles"] = r
		}
		if r := partsOf(v["waiting"]); len(r) > 0 {
			state["waiting_for"] = r
		}
		on["change"] = branch
		state["on"] = on
		return studio("automation", "map", x[2]), []*Setting{setting("set", state, path...)}, nil
	}
	k, name, err := newKey(v)
	if err != nil {
		return "", nil, err
	}
	entity := x[2]
	field := text(v["field"])
	props := d.properties(entity)
	if props[field] == nil {
		return "", nil, errors.New("choose a subject field")
	}
	if x[1] == "trigger" {
		target := text(v["target"])
		if target == field || props[target] == nil || text(v["becomes"]) == "" || text(v["value"]) == "" {
			return "", nil, errors.New("choose another field and fill in both values")
		}
		for _, pair := range [][2]string{{field, "becomes"}, {target, "value"}} {
			if allowed := d.result.values(obj(props[pair[0]])); len(allowed) > 0 && !hasValue(allowed, text(v[pair[1]])) {
				return "", nil, fmt.Errorf("choose a valid value for %s", pair[0])
			}
		}
		t := object{"description": name, "on": object{"entity": entity, "property": field, "becomes": text(v["becomes"])}, "outputs": []any{object{"set": object{"properties": object{target: text(v["value"])}}}}}
		return studio("automation", "rule", k), []*Setting{setting("add", t, "flows", "triggers", k)}, nil
	}
	stages := strings.Split(text(v["stages"]), ",")
	if !designKey.MatchString(field) || len(stages) < 2 || len(stages) > 30 {
		return "", nil, errors.New("choose a simple field and two to thirty values")
	}
	choices := d.result.values(obj(props[field]))
	if len(choices) == 0 && obj(props[field])["type"] != "string" || obj(props[field])["list"] == true {
		return "", nil, errors.New("choose a single choice or text field for workflow stages")
	}
	states := object{}
	for i := len(stages) - 1; i >= 0; i-- {
		s := strings.TrimSpace(stages[i])
		if s == "" || len(choices) > 0 && !hasValue(choices, s) {
			return "", nil, fmt.Errorf("check value %q for %s", s, field)
		}
		state := object{"label": title(s)}
		if i == len(stages)-1 {
			state["final"] = true
		} else {
			next := strings.TrimSpace(stages[i+1])
			if next == s {
				return "", nil, errors.New("consecutive values must differ")
			}
			state["on"] = object{"change": object{"to": fmt.Sprintf("step_%d", i+2), "when": "entity." + field + " == " + strconv.Quote(next)}}
		}
		states[fmt.Sprintf("step_%d", i+1)] = state
	}
	f := object{"label": name, "subject": entity, "initial": "step_1", "start": []any{object{"on": "create", "when": "entity." + field + " == " + strconv.Quote(strings.TrimSpace(stages[0]))}}, "states": states}
	return studio("automation", "map", k), []*Setting{setting("add", f, "flows", "flows", k)}, nil
}
func hasValue(values []any, key string) bool {
	for _, v := range values {
		if text(v) == key {
			return true
		}
	}
	return false
}
