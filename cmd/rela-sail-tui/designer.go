//go:build sqlite

package main

import (
	"net/http"

	"github.com/Sourcehaven-BV/rela-sail/internal/designer"
	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

func localDesigner(path, output string) (http.Handler, error) {
	editor, err := designer.New(designer.Request{Path: path, Destination: output}, false)
	if err != nil {
		return nil, err
	}
	return halyardui.DesignerHandler(editor)
}
