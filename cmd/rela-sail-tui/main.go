// Command rela-sail-tui opens a remote Sail server or a local rela project.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/sourcehaven-bv/halyard-components/go/tuilens"
	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	"github.com/sourcehaven-bv/halyard/go/client/tui"
	"golang.org/x/term"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
)

func main() {
	// Routine server activity can scroll the alternate screen mid-frame.
	slog.SetLogLoggerLevel(slog.LevelWarn)
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		// Errors can quote project files; strip terminal controls.
		fmt.Fprintln(os.Stderr, "rela-sail-tui:", tui.Line(err.Error()))
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("rela-sail-tui", flag.ContinueOnError)
	server := flags.String("server", "", "Sail server URL (optional HALYARD_TOKEN)")
	project := flags.String("project", "", "local project folder or .rela document (desktop access)")
	output := flags.String("design-output", "", "edit a local document structure and save a new copy (sqlite build)")
	start := flags.String("open", "", "page path to open initially")
	palette := flags.String("palette", "", "recognition colours: standard or safe")
	images := flags.Bool("images", true, "display images instead of alt text")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || (*server == "") == (*project == "") {
		return errors.New("specify either --server URL or --project PATH")
	}
	display := tuilens.DetectDisplay(os.Stdin, os.Stdout, os.Environ())
	opts := []tuilens.Option{tuilens.WithDisplay(display)}
	if *palette != "" {
		p, err := tuilens.ParsePalette(*palette)
		if err != nil {
			return err
		}
		opts = append(opts, tuilens.WithPalette(p))
	}
	r := tui.NewRenderers()
	opts = append(opts, tuilens.WithDashboardFieldMinWidth("_context", 100), tuilens.WithDashboardFieldMinWidth("_source", 72))
	tuilens.Register(r, opts...)
	r.MenuScreen = pages.FlyoutScreen
	tui.Block(r, vocab.TypeRecordV1, vocab.DecodeRecordV1, sailRecord)
	cfg := tui.Config{Start: *start, NoImages: !*images, Renderers: r, HTTP: tui.HTTPClient()}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if *output != "" {
		if *server != "" {
			return errors.New("design-output requires a local project")
		}
		handler, err := localDesigner(*project, *output)
		if err != nil {
			return err
		}
		cfg.Server = "http://localhost" + halyardui.Prefix
		cfg.HTTP.Transport = desktopTransport{handler}
		return tui.Run(ctx, cfg)
	}
	if *project != "" {
		return withProject(ctx, *project, cfg, tui.Run)
	}
	base, err := endpoint(*server)
	if err != nil {
		return err
	}
	cfg.Server = base.String()
	cfg.Token = os.Getenv("HALYARD_TOKEN")
	cfg.HTTP.Transport = originTransport{cfg.HTTP.Transport, base.Scheme + "://" + base.Host}
	return tui.Run(ctx, cfg)
}

func endpoint(s string) (*url.URL, error) {
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("expected a server URL without credentials, query or fragment")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, halyardui.Prefix) {
		u = u.JoinPath(halyardui.Prefix)
	}
	return u, nil
}

// Keep the initial period stable for the lifetime of a terminal session.
var compactCalendar = func() bool {
	w, h, err := term.GetSize(int(os.Stdout.Fd()))
	return err == nil && (w < 140 || h < 40)
}()

func calendarPreference(r *http.Request) {
	if compactCalendar {
		r.Header.Set("Sail-Calendar", "week")
	}
}

// rela checks Origin on requests made by native clients too.
type originTransport struct {
	next   http.RoundTripper
	origin string
}

func (t originTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	calendarPreference(r)
	r.Header.Set("Origin", t.origin)
	return t.next.RoundTrip(r)
}

// sailRecord keeps the selectable subject row, using its kind when the
// title is already in the frame. Name-only relations need just one line.
func sailRecord(it tui.Item[vocab.RecordV1]) string {
	it.Props.Key = "" // technical identifier
	fs := it.Props.Fields
	if it.Titled && (it.Block.Class == "detail:subject" || strings.HasPrefix(it.Block.ID, "detail:section:")) && len(fs) > 0 {
		if fs[0].Field == "_kind" {
			it.Props.Fields = fs[1:]
		}
		// A summary is a reading surface. Keep each label beside its own
		// value in reading order, independent of the width of other fields.
		var lines []string
		width := max(8, it.Width-2)
		muted := lipgloss.NewStyle().Faint(true)
		strong := lipgloss.NewStyle().Bold(true)
		for _, f := range it.Props.Fields {
			if v := summaryText(f.Value, width); v != "" {
				if label := summaryText(f.Label, width); label != "" {
					lines = append(lines, muted.Render(label))
				}
				lines = append(lines, strong.Render(v), "")
			}
		}
		if len(lines) > 0 {
			return strings.Join(lines[:len(lines)-1], "\n")
		}
	}
	if it.Titled && len(fs) == 1 && fs[0].Field == "_kind" && fs[0].Value != "" {
		b := *it.Block
		b.Label = fs[0].Value
		it.Block = &b
		it.Props.Fields = nil
	} else if strings.HasPrefix(it.Block.ID, "r:") && len(fs) > 0 {
		var name []string
		for _, f := range fs {
			if f.Field != "_kind" && f.Value != "" {
				name = append(name, f.Value)
			}
		}
		if len(name) > 0 && strings.Join(name, " ") == it.Block.Label {
			it.Props.Fields = nil
		}
	}
	return tuilens.ViewRecord(it)
}

func summaryText(s string, width int) string {
	return ansi.Wrap(strings.Join(strings.Fields(tui.Line(ansi.Strip(s))), " "), width, "")
}
