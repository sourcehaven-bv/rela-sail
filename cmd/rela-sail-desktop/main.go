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

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

var version = "dev"

func main() {
	project := flag.String("project", "", "project folder or .rela document")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	if !halyardui.HasWebClient() {
		log.Fatal("Sail web assets missing. Run just build-desktop.")
	}
	if flag.NArg() == 1 && *project == "" {
		*project = flag.Arg(0)
	} else if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	host := &desktop{ctx: ctx, buffered: runtime.GOOS == "windows"}
	app := application.New(application.Options{
		Name:        "Sail Desktop",
		Description: "Sail Desktop " + version,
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
	if *project != "" {
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(_ *application.ApplicationEvent) {
			go func() {
				ok, err := host.load(func() (string, error) { return *project, nil })
				if err != nil {
					app.Dialog.Info().SetTitle("Sail Desktop").SetMessage(err.Error()).Show()
				} else if ok {
					win.Reload()
				}
			}()
		})
	}
	if err := app.Run(); err != nil {
		host.close()
		log.Fatal(err)
	}
}
