// rela-sail runs rela's HTTP server with the Halyard UI: the Halyard API
// at /api/halyard/ next to rela's own API, and its embedded web client at /.
//
// Usage:
//
//	rela-sail [-project .] [-port 8080] [-bind 127.0.0.1] [-allowed-origin URL]...
//
// With the sqlite tag, rela-sail package --preview builds a local preview.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Sourcehaven-BV/rela-sail/internal/sailversion"

	"github.com/Sourcehaven-BV/rela/pkg/relaserver"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

// coverage-ignore-func: main function - entry point
func main() {
	if len(os.Args) > 1 && os.Args[1] == "package" {
		if err := pack(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	var project string
	check := func(ctx context.Context, path string) error {
		if err := sailversion.Server(ctx, path); err != nil {
			return err
		}
		project = path
		return nil
	}
	os.Exit(relaserver.Main(context.Background(), os.Args, relaserver.WithProjectCheck(check), relaserver.WithUI(halyardui.ProjectBuilder(func() string { return project }))))
}
