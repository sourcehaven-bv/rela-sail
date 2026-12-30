//go:build sqlite

package designer

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type Rules struct {
	Required bool `json:"required"`
	Unique   bool `json:"unique"`
	Min      *int `json:"min,omitempty"`
	Max      *int `json:"max,omitempty"`
	Scale    *int `json:"scale,omitempty"`
}

var currency = regexp.MustCompile("^[A-Z]{3}$")

func (d design) special(p object, c Change) error {
	switch c.Type {
	case "image":
		p["type"] = "file"
		p["display"] = object{"image": true}
	case "url":
		p["type"] = "string"
		p["display"] = object{"link": true}
	case "textarea", "markdown":
		p["type"] = "string"
	case "tags":
		p["type"] = "string"
		p["list"] = true
	case "currency":
		code := strings.ToUpper(strings.TrimSpace(c.Options))
		if !currency.MatchString(code) {
			return errors.New("enter a currency code such as EUR")
		}
		p["type"] = "decimal"
		p["display"] = object{"currency": code}
	case "email":
		if d.schema["types"] == nil {
			d.schema["types"] = object{}
		}
		types := obj(d.schema["types"])
		if types == nil {
			return errors.New("unsupported custom types")
		}
		const name = "sail_email"
		if types[name] == nil {
			types[name] = object{"validations": []any{object{"pattern": `^[^@\s]+@[^@\s]+\.[^@\s]+$`, "error": "Enter an email address such as name@example.com."}}}
		}
		p["type"] = name
	case "external_ref":
		if !designKey.MatchString(c.Options) {
			return errors.New("enter a lowercase system key")
		}
		p["system"] = c.Options
	case "rows":
		fields := object{}
		for _, spec := range strings.Split(c.Options, ",") {
			key, kind, _ := strings.Cut(strings.TrimSpace(spec), ":")
			if !designKey.MatchString(key) || fields[key] != nil || key == "key" {
				return errors.New("enter distinct column keys such as item:string, quantity:integer")
			}
			switch kind {
			case "string", "integer", "decimal", "date", "datetime", "boolean":
			default:
				return fmt.Errorf("use a scalar type for column %s", key)
			}
			fields[key] = object{"type": kind}
		}
		p["rows"] = object{"max": 50, "fields": fields}
	default:
		if obj(d.schema["types"])[c.Type] == nil {
			return fmt.Errorf("unsupported field type %q", c.Type)
		}
	}
	return nil
}

func rules(p object, c Change) error {
	r := c.Rules
	if r == nil {
		return nil
	}
	if c.Field == "title" && !r.Required {
		return errors.New("keep the title required")
	}
	if r.Required && (p["type"] == "rows" || p["type"] == "external_ref") {
		return errors.New("this field is filled after creation")
	}
	if r.Unique && (p["list"] == true || p["type"] == "rows" || p["type"] == "file") {
		return errors.New("only scalar values can be unique")
	}
	if r.Min != nil && r.Max != nil && *r.Max < *r.Min {
		return errors.New("maximum must be at least the minimum")
	}
	if r.Scale != nil && (p["type"] != "decimal" || *r.Scale < 0 || *r.Scale > 30) {
		return errors.New("decimal places must be between 0 and 30")
	}
	if (r.Min != nil || r.Max != nil) && p["type"] != "integer" && p["type"] != "decimal" {
		return errors.New("use bounds on numbers only")
	}
	for key, on := range map[string]bool{"required": r.Required, "unique": r.Unique} {
		if on {
			p[key] = true
		} else {
			delete(p, key)
		}
	}
	if p["type"] == "integer" || p["type"] == "decimal" {
		for key, val := range map[string]*int{"min": r.Min, "max": r.Max, "scale": r.Scale} {
			if val != nil {
				p[key] = *val
			} else {
				delete(p, key)
			}
		}
	}
	return nil
}
