package pages

import (
	"context"
	"fmt"
	"slices"

	"golang.org/x/text/language"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// The mapper's own interface text is in the language the SPA would show
// (frontend/src/i18n/language.ts resolveLanguage): app.language, then the
// browser's languages, limited to app.languages, else the first offered
// language or English. The SPA's per-user choice lives in the browser's
// localStorage, so the server cannot see it.
//
// Operator text (labels from the config and schema) is not translated: it
// is already in the operator's language.
//
// Messages are keyed by their English text. The Dutch entry follows the
// SPA's nl.json where the SPA has the same text.

type langKey struct{}
type acceptKey struct{}

// Lang is a supported interface language.
type Lang string

const (
	LangEN Lang = "en"
	LangNL Lang = "nl"
)

var uiLangs = []Lang{LangEN, LangNL}

// WithAcceptLanguage stores the request's Accept-Language header on ctx.
func WithAcceptLanguage(ctx context.Context, header string) context.Context {
	return context.WithValue(ctx, acceptKey{}, header)
}

// AcceptLanguage is the Accept-Language header stored on ctx.
func AcceptLanguage(ctx context.Context) string {
	accept, _ := ctx.Value(acceptKey{}).(string)
	return accept
}

// WithLang sets the interface language of the pages built with ctx.
func WithLang(ctx context.Context, l Lang) context.Context {
	return context.WithValue(ctx, langKey{}, l)
}

// WithConfigLang resolves the language for cfg and the request on ctx.
func WithConfigLang(ctx context.Context, cfg *v1.Config) context.Context {
	if _, ok := ctx.Value(langKey{}).(Lang); ok {
		return ctx
	}
	accept, _ := ctx.Value(acceptKey{}).(string)
	return WithLang(ctx, ResolveLang(cfg, accept))
}

// ResolveLang picks the interface language as the SPA does.
func ResolveLang(cfg *v1.Config, accept string) Lang {
	var project string
	var offered []Lang
	if cfg != nil {
		project = cfg.App.Language
		for _, l := range cfg.App.Languages {
			if slices.Contains(uiLangs, Lang(l)) {
				offered = append(offered, Lang(l))
			}
		}
	}
	if len(offered) == 0 {
		offered = uiLangs
	}
	candidates := []string{project}
	if tags, _, err := language.ParseAcceptLanguage(accept); err == nil {
		for _, t := range tags {
			candidates = append(candidates, t.String())
		}
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		tag, err := language.Parse(c)
		if err != nil {
			continue
		}
		base, _ := tag.Base()
		if l := Lang(base.String()); slices.Contains(offered, l) {
			return l
		}
	}
	if cfg != nil && len(cfg.App.Languages) > 0 {
		return offered[0]
	}
	return LangEN
}

// langOf is the language set on ctx; English when none is.
func langOf(ctx context.Context) Lang {
	if ctx != nil {
		if l, ok := ctx.Value(langKey{}).(Lang); ok {
			return l
		}
	}
	return LangEN
}

// langFrom reads the language from a context, an Input or a Lang.
func langFrom(src any) Lang {
	switch v := src.(type) {
	case Lang:
		return v
	case Input:
		return v.Lang
	case *Input:
		return v.Lang
	case context.Context:
		return langOf(v)
	}
	return LangEN
}

// T is the message en in the language of src: a context, an Input or a
// Lang.
func T(src any, en string) string {
	if langFrom(src) == LangNL {
		if s, ok := nl[en]; ok {
			return s
		}
	}
	return en
}

// Tf formats the message format en in the language of ctx. A Dutch format
// that orders its arguments differently uses explicit indexes (%[2]s).
func Tf(src any, en string, args ...any) string {
	return fmt.Sprintf(T(src, en), args...)
}
