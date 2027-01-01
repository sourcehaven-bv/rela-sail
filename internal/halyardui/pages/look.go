package pages

import (
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// typeExternalRef is the property type of an id in another system
// (metamodel.PropertyTypeExternalRef).
const typeExternalRef = "external_ref"

// FieldLook is how a block draws its fields beyond their text (vocabulary 2):
// the recognition color or tone of an enum value, one colored tag per
// value of a multi-select and a link on a URL or external-reference value.
// Presentation only: the field value keeps the text every client and the
// outline show.
type FieldLook struct {
	Looks []vocab.Look
	Tags  []vocab.Fieldtag
	Links []vocab.Fieldlink
}

// Decorate adds the look of property name of an entity of type typ with
// stored value val to lk under field key name. A nil lk takes nothing.
//
// A multi-select (a list property with enum values, as the SPA's
// MultiSelectWidget) gets a tag per value with the value's own swatch, none
// without one, and no field look. A single styled enum value gets its
// swatch, and any explicitly configured tone (Values.Tone). A
// property with the link format gets its URL as the link when the scheme
// is http, https or mailto; an external reference its address when that is
// http or https. Any other address stays text.
func (v Values) Decorate(typ, name string, val any, lk *FieldLook) {
	if lk == nil {
		return
	}
	p, ct, ok := v.prop(typ, name)
	if ok {
		if href := v.linkOf(p, val); href != "" {
			lk.Links = append(lk.Links, vocab.Fieldlink{Field: name, Href: href})
		}
	}
	if list, isList := val.([]any); isList && ok && p.List && (len(p.Values) > 0 || ct != nil) {
		for _, x := range list {
			label := v.Text(typ, name, x)
			if label == "" {
				continue
			}
			lk.Tags = append(lk.Tags, vocab.Fieldtag{Field: name, Label: label, Color: v.Swatch(typ, name, x)})
		}
		return
	}
	sw, tone := v.Swatch(typ, name, val), v.Tone(typ, name, val)
	if sw != nil || tone != "" {
		l := vocab.Look{Key: name, Color: sw, Tone: vocab.KnownTone(tone)}
		lk.Looks = append(lk.Looks, l)
	}
}

// linkOf is the href of value val of property p, or "".
func (v Values) linkOf(p v1.PropertyDef, val any) string {
	if p.Type == typeExternalRef {
		_, u := externalRef(val)
		if h := linkHref(u); h != "" && !isMailto(h) {
			return h
		}
		return ""
	}
	if p.Display == nil || !p.Display.Link {
		return ""
	}
	if list, ok := val.([]any); ok && len(list) > 0 {
		val = list[0]
	}
	s, _ := val.(string)
	return linkHref(s)
}

// externalRef reads an external_ref value: its id and its address. A
// table cell may carry the id alone as a string.
func externalRef(val any) (id, addr string) {
	switch t := val.(type) {
	case string:
		return t, ""
	case []any:
		if len(t) > 0 {
			return externalRef(t[0])
		}
	case map[string]any:
		id, _ = t["id"].(string)
		addr, _ = t["url"].(string)
	}
	return id, addr
}

// linkHref is the href of a stored URL shown as a link, or "" when it must
// stay text, as the SPA's linkHref: only http, https and mailto, the parsed
// form rather than the raw string, and a mailto without its query or
// fragment, so a cut-off cell cannot hide a ?bcc=.
func linkHref(s string) string {
	if s == "" || strings.ContainsAny(s, "\x00\r\n") {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	switch u.Scheme {
	case "http", "https":
		if u.Host == "" || u.User != nil {
			return ""
		}
	case "mailto":
		u.RawQuery, u.Fragment, u.RawFragment, u.ForceQuery = "", "", "", false
		if u.Opaque == "" {
			return ""
		}
	default:
		return ""
	}
	return u.String()
}

func isMailto(href string) bool {
	u, err := url.Parse(href)
	return err == nil && u.Scheme == "mailto"
}

// Thumb is the server path of the image of entity type typ, address addr
// and plural plural: the first image property (display: image) in name
// order whose value in props names a file, as the download route of that
// file. "" when there is none. The route checks access on its own.
func (v Values) Thumb(typ, plural, addr string, props map[string]any) string {
	if v.schema == nil || plural == "" || addr == "" {
		return ""
	}
	def := v.schema.Entities[typ]
	for _, name := range slices.Sorted(maps.Keys(def.Properties)) {
		p := def.Properties[name]
		if p.Type != "file" || p.Display == nil || !p.Display.Image {
			continue
		}
		if file := firstFileName(props[name]); file != "" {
			return AttachmentDownloadPath(plural, addr, name, file)
		}
	}
	return ""
}

// firstFileName is the name of the first file a file property value
// references, as the SPA's fileRefNames: the last path segment of each
// stored entry, sorted.
func firstFileName(val any) string {
	var names []string
	add := func(x any) {
		s, _ := x.(string)
		segs := splitPathish(s)
		if len(segs) > 0 && segs[len(segs)-1] != ".." {
			names = append(names, segs[len(segs)-1])
		}
	}
	if list, ok := val.([]any); ok {
		for _, x := range list {
			add(x)
		}
	} else {
		add(val)
	}
	if len(names) == 0 {
		return ""
	}
	slices.Sort(names)
	return names[0]
}

// splitPathish splits s on / and \, dropping empty and "." segments.
func splitPathish(s string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == '/' || s[i] == '\\' {
			if seg := s[start:i]; seg != "" && seg != "." {
				out = append(out, seg)
			}
			start = i + 1
		}
	}
	return out
}
