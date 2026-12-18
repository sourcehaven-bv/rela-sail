package halyardui

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/action"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/domain/manifest"
	"github.com/vloothuis-lieuwes/halyard/go/server"
	"github.com/vloothuis-lieuwes/halyard/go/server/fit"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
)

// Mirror the optional group property in halyard-components until the
// pinned Go vocabulary includes it. Never mutate the shared catalog.
var componentCatalog = func() *manifest.Catalog {
	m := *vocab.Manifest
	group := *m.Markup["group@1"]
	if group.Props["relationList"] != nil {
		return vocab.Catalog
	}
	m.Markup = maps.Clone(m.Markup)
	group.Props = maps.Clone(group.Props)
	group.Props["relationList"] = &manifest.Member{Type: "string", Default: []byte(`""`),
		Doc: "Linked records on an item page. inline shows linked titles on one line when they fit. list shows a row per record with fields. Other values use the ordinary group."}
	m.Markup["group@1"] = &group
	return manifest.MustCatalog(&m)
}()

// serverOptions configures the Halyard binding. The binding applies the
// type fallback to every page, stream frame and outcome frame: each block,
// markup entry or link of a type outside the caps becomes the fallback
// the components manifest declares (vocabulary section 7), with
// the components' code fallbacks for the steps its expressions cannot
// write, in the labels returns for the request (nil: English). Core also
// rewrites action selectors and placeholders. Then it applies the caps
// fallback: no flyout region without halyard-components.flyout@1, no bulk actions without many@1, no
// action with a file input without upload@1 (core 10.2, 6.8, 6.5.2).
func serverOptions(hub *server.Hub, heartbeat time.Duration, logger *slog.Logger,
	labels func(context.Context) vocab.Labels) server.Options {
	return server.Options{Hub: hub, Heartbeat: heartbeat, Logger: logger, MaxUpload: pages.MaxUpload,
		Catalog: componentCatalog, Fallbacks: vocab.FallbacksWith(labels)}
}

// restrict does what the binding's fallback does not: it drops a lens
// outside caps with its props, and every decoration outside caps. Without
// upload@1 it removes optional file input blocks, so such a form still
// offers its actions; the binding then leaves out only the actions of a
// form with a required file input. The binding runs the type fallback after this and
// drops a decoration that no longer applies to an item's new type.
func restrict(p *halyard.Page, caps manifest.Caps) {
	if p.Lens != "" && !caps.Has(p.Lens) {
		p.Lens, p.Props = "", nil
	}
	if !caps.Has(halyard.UploadCap) {
		dropFileInputs(p)
	}
	fit.TrimDecor(p, componentCatalog, caps)
}

// dropFileInputs removes the optional file input blocks of every form: a
// client without upload@1 cannot fill one, and text cannot stand in for a
// file (core 6.5.2). A range that started or ended on a removed block
// moves to its nearest kept block; a range left empty is removed.
func dropFileInputs(p *halyard.Page) {
	drop := map[string]bool{}
	for _, b := range p.Blocks {
		if b.Type != baseline.TypeInputV1 {
			continue
		}
		if in, _, ok := baseline.DecodeInputV1(b.Props); ok && in.Input == action.InputFile && !in.Required {
			drop[b.ID] = true
		}
	}
	if len(drop) == 0 {
		return
	}
	pos := map[string]int{}
	for i, b := range p.Blocks {
		pos[b.ID] = i
	}
	markup := p.Markup[:0:0]
	for _, m := range p.Markup {
		if m.Start != "" && (drop[m.Start] || drop[m.End]) {
			i, j := pos[m.Start], pos[m.End]
			for i <= j && drop[p.Blocks[i].ID] {
				i++
			}
			for j >= i && drop[p.Blocks[j].ID] {
				j--
			}
			if i > j {
				continue
			}
			m.Start, m.End = p.Blocks[i].ID, p.Blocks[j].ID
		}
		markup = append(markup, m)
	}
	p.Markup = markup
	p.Blocks = slices.DeleteFunc(slices.Clone(p.Blocks), func(b halyard.Block) bool { return drop[b.ID] })
}
