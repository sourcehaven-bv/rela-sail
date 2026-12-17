package pages

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

// Index names and labels of configuration groups. A hit links to the
// existing editor by its original position, even while filtering.
func configureIndex(in Input, files []configFile) (Built, error) {
	q := strings.TrimSpace(in.Target.Query.Get("q"))
	path := func(v url.Values) string { return viewPath(in.Target, v, "configure") }
	p := &halyard.Page{Title: T(in, "Configure")}
	search := queryFormAction("search", T(in, "Search"), path(nil), []formInput{{Name: "q", Label: T(in, "Find a type, property or screen"), Type: "text", Value: q}})
	search.Key = "/"
	p.Actions = append(p.Actions, search)
	if q == "" {
		for _, f := range files {
			p.Blocks = append(p.Blocks, admEntry(f.name, f.label, f.file))
			p.Actions = append(p.Actions, admOpen("open:"+f.name, f.label, f.name, path(url.Values{"file": {f.name}})))
		}
		return Built{Page: p}, nil
	}
	p.Actions = append(p.Actions, admNav("reset", T(in, "Back"), path(nil)))
	const size = 40
	start := max(0, atoiOr(in.Target.Query.Get("offset"), 0))
	hits := 0
	words := strings.Fields(strings.ToLower(q))
	for _, f := range files {
		if len(f.tree) == 0 {
			continue
		}
		var tree any
		if err := json.Unmarshal(f.tree, &tree); err != nil {
			return Built{}, err
		}
		var walk func(any, []string, string)
		walk = func(node any, idx []string, parent string) {
			for i, c := range configChildren(node) {
				switch c.value().(type) {
				case map[string]any, []any:
				default:
					continue
				}
				label := configLabel(c)
				full := parent + " / " + label
				haystack := strings.ToLower(full)
				match, direct := true, false
				local := strings.ToLower(label)
				for _, w := range words {
					direct = direct || strings.Contains(local, w)
					if !strings.Contains(haystack, w) {
						match = false
						break
					}
				}
				next := append(idx, strconv.Itoa(i))
				if match && direct {
					hits++
					if hits > start && len(p.Blocks) < size {
						id := "hit" + strconv.Itoa(hits)
						p.Blocks = append(p.Blocks, admEntry(id, label, parent))
						p.Actions = append(p.Actions, admOpen("open:"+id, T(in, "Open"), id, path(url.Values{"file": {f.name}, "item": next})))
					}
				}
				if len(next) < 5 {
					walk(c.value(), next, full)
				}
			}
		}
		walk(tree, nil, f.label)
	}
	if len(p.Blocks) == 0 {
		p.Blocks = append(p.Blocks, admEntry("empty", T(in, "No matching settings"), ""))
	}
	if hits-start > size {
		p.Actions = append(p.Actions, admNav("more", T(in, "More"), path(url.Values{"q": {q}, "offset": {strconv.Itoa(start + size)}})))
	}
	return Built{Page: p}, nil
}
