//go:build sqlite

// sail-design hosts one local design on loopback. Paths come only from the CLI.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/Sourcehaven-BV/rela-sail/internal/designer"
	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

func main() {
	src := flag.String("source", "", "closed .rela to copy")
	dest := flag.String("output", "", "new .rela file to save after review")
	port := flag.Int("port", 0, "loopback port (default automatic)")
	flag.Parse()
	if *dest == "" {
		log.Fatal("provide -output new.rela")
	}
	editor, err := designer.New(designer.Request{Path: *src, Destination: *dest}, false)
	if err != nil {
		log.Fatal(err)
	}
	handler, err := halyardui.DesignerHandler(editor)
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatal(err)
	}
	origin := "http://" + ln.Addr().String()
	fmt.Println(origin)
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != ln.Addr().String() || (r.Method != "GET" || r.Header.Get("Origin") != "") && r.Header.Get("Origin") != origin {
			http.Error(w, "local requests only", 403)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		handler.ServeHTTP(w, r)
	})}
	log.Fatal(srv.Serve(ln))
}
