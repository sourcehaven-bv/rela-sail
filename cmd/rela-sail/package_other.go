//go:build !sqlite

package main

import "errors"

func pack([]string) error { return errors.New("packaging requires SQLite support. Run just build-preview") }
