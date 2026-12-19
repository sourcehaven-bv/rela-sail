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
	if *project != "" {
		if err := host.open(*project); err != nil {
			host.problem = err.Error()
		}
	}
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
	app.Window.NewWithOptions(application.WebviewWindowOptions{Title: "Sail Desktop", Width: 1280, Height: 840, MinWidth: 420, MinHeight: 400})
	if err := app.Run(); err != nil {
		host.close()
		log.Fatal(err)
	}
}
