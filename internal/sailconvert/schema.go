package sailconvert

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

// Directions of a relation, seen from an entity.
const (
	incoming uiconf.Direction = "incoming"
	outgoing uiconf.Direction = "outgoing"
)

// Schema is the part of a project's schema the conversion reads: the names
// of the entity types and the two sides of each relation. rela exports no
// schema loader, so this follows rela's rules for `includes:`,
// `namespace:` and `extends:`.
type Schema struct {
	types     map[string]bool
	aliases   map[string]string // lower case alias to type
	abstract  map[string]bool
	variants  map[string][]string // abstract type to the types that extend it
	relations map[string]sides
}

type sides struct {
	From []string `yaml:"from"`
	To   []string `yaml:"to"`
}

type schemaFile struct {
	Namespace string   `yaml:"namespace"`
	Includes  []string `yaml:"includes"`
	Entities  map[string]struct {
		Aliases  []string `yaml:"aliases"`
		Abstract any      `yaml:"abstract"`
		Extends  string   `yaml:"extends"`
	} `yaml:"entities"`
	Relations map[string]sides `yaml:"relations"`
}

// LoadSchema reads the schema of the project in dir: schema.yaml, or
// metamodel.yaml under its old name, with the files it includes.
func LoadSchema(dir fs.FS) (Schema, error) {
	s := Schema{types: map[string]bool{}, aliases: map[string]string{}, abstract: map[string]bool{},
		variants: map[string][]string{}, relations: map[string]sides{}}
	root := "schema.yaml"
	if _, err := fs.Stat(dir, root); errors.Is(err, fs.ErrNotExist) {
		root = "metamodel.yaml"
	}
	return s, s.add(dir, root, map[string]bool{})
}

// add reads file name and its includes into s. Include paths are relative
// to the project, as in rela.
func (s Schema) add(dir fs.FS, name string, seen map[string]bool) error {
	root := len(seen) == 0
	name = path.Clean(strings.TrimLeft(name, "/")) // rela joins it to the project directory
	if seen[name] {
		return nil
	}
	seen[name] = true
	b, err := fs.ReadFile(dir, name)
	if err != nil {
		return fmt.Errorf("schema: %w", err)
	}
	var f schemaFile
	if err := yaml.Unmarshal(b, &f); err != nil {
		return fmt.Errorf("schema: %s: %w", name, err)
	}
	// A namespace prefixes the names its file declares. In the root file it
	// is an IRI and prefixes nothing.
	own := func(n string) string {
		if root || f.Namespace == "" {
			return n
		}
		return f.Namespace + "." + n
	}
	ref := func(n string) string {
		if _, local := f.Entities[n]; local {
			return own(n)
		}
		return n
	}
	for n, e := range f.Entities {
		if e.Abstract != nil && e.Abstract != false {
			s.abstract[own(n)] = true
			continue
		}
		s.types[own(n)] = true
		for _, a := range append(e.Aliases, n) {
			s.aliases[strings.ToLower(own(a))] = own(n)
		}
		switch e.Extends {
		case "":
		case n: // a type cannot extend itself, so this is the root's
			s.variants[n] = append(s.variants[n], own(n))
		default:
			s.variants[ref(e.Extends)] = append(s.variants[ref(e.Extends)], own(n))
		}
	}
	for n, r := range f.Relations {
		var out sides
		for _, t := range r.From {
			out.From = append(out.From, ref(t))
		}
		for _, t := range r.To {
			out.To = append(out.To, ref(t))
		}
		s.relations[own(n)] = out
	}
	for _, inc := range f.Includes {
		if err := s.add(dir, inc, seen); err != nil {
			return err
		}
	}
	return nil
}

// typeName is the name of entity type name, which may be an alias. It is ""
// when the schema has no such type.
func (s Schema) typeName(name string) string {
	if s.types[name] {
		return name
	}
	return s.aliases[strings.ToLower(name)]
}

// direction is the direction of relation rel seen from entity type typ:
// want when it is set, else the only one there is. It reports false when
// typ is not on that side, or is on both sides and want is empty. rela
// refuses an anchor in both cases.
func (s Schema) direction(rel, typ string, want uiconf.Direction) (uiconf.Direction, bool) {
	on := func(side []string) bool {
		return slices.ContainsFunc(side, func(t string) bool {
			return t == typ || s.abstract[t] && slices.Contains(s.variants[t], typ)
		})
	}
	r := s.relations[rel]
	out, in := on(r.From), on(r.To)
	switch want {
	case outgoing:
		return want, out
	case incoming:
		return want, in
	}
	if out {
		return outgoing, !in
	}
	return incoming, in
}

// flip is the direction seen from the other side of the relation.
func flip(d uiconf.Direction) uiconf.Direction {
	if d == incoming {
		return outgoing
	}
	return incoming
}
