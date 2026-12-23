//go:build sailwalks

// Enabled only for the disposable coverage binary.
package main

import (
	"os"
	"path/filepath"
	"runtime/coverage"
	"time"
)

func init() {
	dir := os.Getenv("GOCOVERDIR")
	if dir == "" {
		return
	}
	request := filepath.Join(dir, "request")
	go func() {
		for range time.Tick(5 * time.Millisecond) {
			if _, err := os.Stat(request); err != nil {
				continue
			}
			if err := coverage.WriteCountersDir(dir); err != nil {
				panic(err)
			}
			if err := os.Remove(request); err != nil {
				panic(err)
			}
		}
	}()
}
