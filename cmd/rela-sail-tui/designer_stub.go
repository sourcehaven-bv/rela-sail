//go:build !sqlite

package main

import (
	"errors"
	"net/http"
)

func localDesigner(string, string) (http.Handler, error) {
	return nil, errors.New("design-output requires a build with -tags sqlite")
}
