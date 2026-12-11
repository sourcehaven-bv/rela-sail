// rela-sail runs rela's HTTP server with the Halyard UI: the Halyard API
// at /api/halyard/ next to rela's own API, and its embedded web client at /.
//
// Usage:
//
//	rela-sail [-project .] [-port 8080] [-bind 127.0.0.1] [-allowed-origin URL]...
//
// The program is [relaserver.Main]; this main only chooses the UI.
package main

import (
	"context"
	"os"

	"github.com/Sourcehaven-BV/rela/pkg/relaserver"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

// coverage-ignore-func: main function - entry point
func main() {
	os.Exit(relaserver.Main(context.Background(), os.Args, relaserver.WithUI(halyardui.Builder())))
}
