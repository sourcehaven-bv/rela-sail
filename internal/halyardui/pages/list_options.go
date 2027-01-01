package pages

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
	halyard "github.com/sourcehaven-bv/halyard/go"
)

// View options are UI state, never part of a shared project or its history.
// Only choice keys are stored. Re-check them against the current list on read.
type listOptionsKey struct{}

func WithListOptions(ctx context.Context, project string) context.Context {
	return context.WithValue(ctx, listOptionsKey{}, project)
}

type listOptions struct {
	file   string
	fields []formInput
}

func (l *listDef) prepareOptions(ctx context.Context, in Input) {
	project, _ := ctx.Value(listOptionsKey{}).(string)
	root, err := os.UserConfigDir()
	if project == "" || err != nil || l.named != nil || l.id == "" || in.Target.Read.World != "" || in.Target.Read.AsOf != "" || l.cfg.Order == "manual" || l.orderedTab(in) {
		return
	}
	key := sha256.Sum256([]byte(strings.Join([]string{project, principalOf(ctx), in.Target.Space, l.id}, "\x00")))
	o := &listOptions{file: filepath.Join(root, "Sail", "views", fmt.Sprintf("%x.json", key))}
	saved := map[string]string{}
	if data, err := os.ReadFile(o.file); err == nil {
		_ = json.Unmarshal(data, &saved)
	}
	pick := func(name, label string, choices []choice) string {
		choices = append([]choice{{Value: "default", Label: T(in, "App default")}}, choices...)
		v := saved[name]
		if !slices.ContainsFunc(choices, func(c choice) bool { return c.Value == v }) {
			v = "default"
		}
		o.fields = append(o.fields, formInput{Name: name, Label: T(in, label), Type: "choice", Value: v, Choices: choices, Required: true})
		return v
	}
	groups := []choice{{Value: "none", Label: T(in, "None")}}
	var sorts []choice
	for _, c := range l.columns() {
		k := c.Property
		if k == "" || c.Relation != "" {
			continue
		}
		name := l.label(c)
		if l.sortable(k) {
			sorts = append(sorts, choice{Value: k, Label: Tf(in, "%s ascending", name)}, choice{Value: "-" + k, Label: Tf(in, "%s descending", name)})
		}
		p, ok := l.def.Properties[k]
		if !ok || p.List || k == "title" || k == l.def.Primary || p.Type == "file" || p.Type == "external_ref" {
			continue
		}
		groups = append(groups, choice{Value: "value:" + k, Label: name})
		if p.Type == "date" || p.Type == "datetime" {
			groups = append(groups, choice{Value: "relative:" + k, Label: name + " · " + T(in, "Relative dates")}, choice{Value: "relative_weeks:" + k, Label: name + " · " + T(in, "Relative weeks")})
		}
	}
	if (len(groups) > 1 || l.grouped()) && !in.Sail.List(l.id).ListedGroupsOnly {
		g := pick("group", "Group by", groups)
		if g == "none" {
			l.cfg.GroupBy = nil
		} else if scheme, key, ok := strings.Cut(g, ":"); ok {
			gb := &uiconf.ListGroupBy{Property: key}
			if scheme != "value" {
				// ListBuckets is behind the public config alias. Decode its scalar form.
				mode := uiconf.BucketsRelative
				if scheme == "relative_weeks" {
					mode = uiconf.BucketsRelativeWeeks
				}
				raw, _ := json.Marshal(map[string]string{"property": key, "buckets": mode})
				if json.Unmarshal(raw, gb) != nil {
					return
				}
			}
			if l.cfg.GroupBy != nil {
				gb.MaxRows = l.cfg.GroupBy.MaxRows
			}
			l.cfg.GroupBy = gb
		}
	}
	if len(sorts) > 0 {
		if v := pick("sort", "Sort", sorts); v != "default" {
			l.preferredSort = v
		}
	}
	if v := pick("density", "Density", []choice{{Value: "compact", Label: T(in, "Compact")}, {Value: "comfortable", Label: T(in, "Comfortable")}}); v != "default" {
		l.density = v
	}
	l.options = o
}

func (o *listOptions) save(s *halyard.Submit) (*halyard.Outcome, error) {
	values := map[string]string{}
	for _, f := range o.fields {
		v, _ := s.Values[f.Name].(string)
		if !slices.ContainsFunc(f.Choices, func(c choice) bool { return c.Value == v }) {
			return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/" + f.Name, Detail: f.Label}), nil
		}
		if v != "default" {
			values[f.Name] = v
		}
	}
	if len(values) == 0 {
		if err := os.Remove(o.file); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	} else {
		dir := filepath.Dir(o.file)
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		file, err := os.CreateTemp(dir, ".view-*")
		if err != nil {
			return nil, err
		}
		defer os.Remove(file.Name())
		err = json.NewEncoder(file).Encode(values)
		closeErr := file.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if err = os.Rename(file.Name(), o.file); err != nil {
			return nil, err
		}
	}
	return Stored("", nil), nil
}
