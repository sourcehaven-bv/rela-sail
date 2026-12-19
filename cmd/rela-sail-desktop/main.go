//go:build desktop

// Command rela-sail-desktop hosts Sail's embedded web client in Wails.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"

	"github.com/Sourcehaven-BV/rela-sail/internal/sailversion"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

func main() {
	project := flag.String("project", "", "project folder or .rela document")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(sailversion.Version, sailversion.PR, sailversion.Commit)
		return
	}
	if !halyardui.HasWebClient() {
		log.Fatal("Sail web assets missing. Run just build-desktop.")
	}
	positional := flag.NArg() == 1
	if flag.NArg() == 1 && *project == "" {
		*project = flag.Arg(0)
	} else if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	host := &desktop{ctx: ctx, buffered: runtime.GOOS == "windows"}
	host.loadRecent()
	if !positional && *project != "" {
		if _, err := host.load(func() (string, error) { return *project, nil }, false, false); err != nil {
			host.failure(err)
		}
	}
	app := application.New(application.Options{
		Name:        "Sail Desktop",
		Description: "Sail Desktop " + sailversion.Version,
		Assets:      application.AssetOptions{Handler: host},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		OnShutdown:  func() { cancel(); host.close() },
	})
	host.pick = func(folder bool) (string, error) {
		opts := &application.OpenFileDialogOptions{Title: "Open project folder", CanChooseDirectories: folder, CanChooseFiles: !folder}
		if !folder {
			opts.Title = "Open rela document"
			opts.Filters = []application.FileFilter{{DisplayName: "rela documents", Pattern: "*.rela"}}
		}
		return app.Dialog.OpenFileWithOptions(opts).PromptForSingleSelection()
	}
	host.browse = app.Browser.OpenURL
	host.confirm = func(title, message, ok string) bool {
		ch := make(chan bool, 1)
		dialog := app.Dialog.Question().SetTitle(title).SetMessage(message)
		dialog.AddButton(ok).OnClick(func() { ch <- true })
		dialog.AddButton("Cancel").SetAsDefault().SetAsCancel().OnClick(func() { ch <- false })
		dialog.Show()
		select {
		case answer := <-ch:
			return answer
		case <-ctx.Done():
			return false
		}
	}
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{Title: "Sail Desktop", Width: 1280, Height: 840, MinWidth: 420, MinHeight: 400})
	openFile := func(path string) {
		ok, err := host.load(func() (string, error) { return path, nil }, false, true)
		if err != nil {
			host.failure(err)
			host.mu.Lock()
			busy := host.project != nil
			host.mu.Unlock()
			if busy {
				app.Dialog.Info().SetTitle("Sail Desktop").SetMessage(err.Error()).Show()
				return
			}
		}
		if ok || err != nil {
			win.Reload()
		}
	}
	app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(e *application.ApplicationEvent) { go openFile(e.Context().Filename()) })
	if positional {
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(_ *application.ApplicationEvent) { go openFile(*project) })
	}
	if err := app.Run(); err != nil {
		host.close()
		log.Fatal(err)
	}
}
