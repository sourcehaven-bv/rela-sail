//go:build sailapple && sqlite

package main

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Sourcehaven-BV/rela-sail/internal/designer"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/manifest"
)

type change = designer.Change
type relationChange = designer.RelationChange

func designDocument(c documentCommand) (documentReply, error) {
	for _, session := range documents.open {
		if session.path == c.Path && c.Path != "" {
			return documentReply{}, errors.New("close this app in all windows before copying it")
		}
	}
	result, err := designer.Build(designer.Request{Path: c.Path, Destination: c.Destination, TemporaryDirectory: c.TemporaryDirectory, AppName: c.AppName, Body: c.Body})
	return documentReply{Data: result.Data}, err
}

// Protected by the same document lock as the SQLite sessions.
var editors = map[string]*designer.Editor{}

func editorCommand(c documentCommand) (documentReply, error) {
	var reply documentReply
	e := editors[c.Session]
	if c.Session == "" {
		return reply, errors.New("missing design session")
	}
	if c.Op == "designer-open" {
		if e != nil {
			return reply, errors.New("duplicate design session")
		}
		for _, session := range documents.open {
			if session.path == c.Path {
				return reply, errors.New("close this app before editing its structure")
			}
		}
		editor, err := designer.New(designer.Request{Path: c.Path, Destination: c.Destination, TemporaryDirectory: c.TemporaryDirectory, AppName: c.AppName}, true)
		if err == nil {
			editors[c.Session] = editor
		}
		return reply, err
	}
	if e == nil {
		return reply, errors.New("design session ended")
	}
	var value any
	var err error
	caps, err := manifest.ParseCaps(c.Capabilities)
	if err != nil {
		return reply, err
	}
	switch c.Op {
	case "designer-close":
		delete(editors, c.Session)
		return reply, nil
	case "designer-read":
		value = e.Snapshot()
	case "designer-page":
		value, err = e.Page(context.Background(), c.Route, caps)
	case "designer-submit":
		var submit halyard.Submit
		if err = json.Unmarshal(c.Body, &submit); err == nil {
			value, err = e.Submit(context.Background(), &submit, caps)
		}
	case "designer-accept":
		var changes []change
		if err = json.Unmarshal(c.Body, &changes); err == nil {
			err = e.Accept(changes)
		}
		return reply, err
	default:
		return reply, errors.New("unknown editor operation")
	}
	if err != nil {
		return reply, err
	}
	reply.Data, err = json.Marshal(value)
	return reply, err
}
