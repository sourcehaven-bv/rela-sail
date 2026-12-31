//go:build sqlite

// sail-design serves only a new blank draft. Existing documents stay in-process.
package main

import (
	"crypto/rand"
	"crypto/subtle"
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
	dest := flag.String("output", "", "new .rela file to save after review")
	port := flag.Int("port", 0, "loopback port (default automatic)")
	flag.Parse()
	if *dest == "" {
		log.Fatal("provide -output new.rela")
	}
	editor, err := designer.New(designer.Request{Destination: *dest}, false)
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
	password := rand.Text()
	fmt.Printf("http://%s\nUser: sail\nSession password: %s\n", ln.Addr(), password)
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: protect(ln.Addr().String(), password, handler)}
	log.Fatal(srv.Serve(ln))
}

func protect(host, password string, handler http.Handler) http.Handler {
	origin := "http://" + host
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || (r.Method != "GET" || r.Header.Get("Origin") != "") && r.Header.Get("Origin") != origin {
			http.Error(w, "local requests only", 403)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		user, provided, ok := r.BasicAuth()
		if !ok || user != "sail" || subtle.ConstantTimeCompare([]byte(provided), []byte(password)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="Sail designer"`)
			http.Error(w, "session password required", http.StatusUnauthorized)
			return
		}
		r.Header.Del("Authorization")
		handler.ServeHTTP(w, r)
	})
}
