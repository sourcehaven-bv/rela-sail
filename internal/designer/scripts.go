//go:build sqlite

package designer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	h "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/server"
	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/ast"
	"github.com/yuin/gopher-lua/parse"
)

var scriptFile = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,62}\.lua$`)

const scriptLimit = 32768

func readScripts(config string) (object, error) {
	out := object{}
	dir := filepath.Join(config, "scripts")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !scriptFile.MatchString(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() > scriptLimit {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		out[entry.Name()] = string(b)
	}
	return out, nil
}
func compileScript(name, code string) ([]ast.Stmt, *lua.FunctionProto, error) {
	if strings.TrimSpace(code) == "" || len(code) > scriptLimit {
		return nil, nil, errors.New("enter up to 32 KiB of Lua")
	}
	chunk, err := parse.Parse(strings.NewReader(code), name)
	if err != nil {
		return nil, nil, err
	}
	proto, err := lua.Compile(chunk, name)
	return chunk, proto, err
}
func writeScript(config string, scripts object, s *Setting) error {
	if s.Suggested || len(s.Path) != 2 || !scriptFile.MatchString(s.Path[1]) {
		return errors.New("choose a script file manually")
	}
	name := s.Path[1]
	dir := filepath.Join(config, "scripts")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	_, exists := scripts[name]
	if s.Operation == "remove" && exists {
		delete(scripts, name)
		return os.Remove(path)
	}
	flags := os.O_WRONLY
	switch {
	case s.Operation == "add" && !exists:
		flags |= os.O_CREATE | os.O_EXCL
	case s.Operation == "set" && exists:
		flags |= os.O_TRUNC
	default:
		return errors.New("check the script name and operation")
	}
	if _, _, err := compileScript(name, s.Value); err != nil {
		return err
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(s.Value)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	scripts[name] = s.Value
	return closeErr
}
func scriptStarter(entity string) string {
	return fmt.Sprintf(`local event = rela.flow.emit({
    type = "form",
    title = "New %s",
    fields = {
        {name = "title", label = "Title", type = "text", required = true}
    },
    actions = {{"submit", "Create"}, {"cancel", "Cancel"}}
})
if event.action == "cancel" then return end
return rela.create_entity(%q, {title = event.data.title})
`, title(entity), entity)
}
func (e *Editor) scriptPage(p screen, x []string) (*h.Page, error) {
	d := e.current
	scripts := d.result.scripts
	p.Title = "Lua scripts"
	if len(x) == 1 {
		for _, k := range sortedKeys(scripts) {
			p.row(k, compact(text(scripts[k])), studio("scripts", "file", k))
		}
		p.row("New script", "Blank Lua file", studio("scripts", "new", ""))
		if e.apple {
			p.row("Create with Apple Intelligence", "Describe the record a form should create", "/design/assistant/script")
		}
		p.group(0, "Scripts")
		start := len(p.Blocks)
		for _, k := range d.result.options("entity") {
			p.row("Create "+title(k), strings.Join(studioKeys(d.properties(k)), ", "), studio("scripts", "new", k))
		}
		p.group(start, "Start with a form")
		p.row("API examples", "Available in the sample runner", studio("scripts", "help", ""))
		return p.Page, nil
	}
	if len(x) != 3 {
		return nil, server.ErrNotFound
	}
	k := x[2]
	code, ok := scripts[k].(string)
	p.Title = k
	switch x[1] {
	case "help":
		p.Title = "Sample API"
		p.row("Read a sample record", `local item = rela.get_entity("SAMPLE")
return item.properties.title`, "")
		p.row("Show a message", `print("Hello")`, "")
		if entities := d.result.options("entity"); len(entities) > 0 {
			p.row("Ask for input", scriptStarter(entities[0]), "")
		}
		p.row("Test limits", "Uses synthetic records. Loops, functions, concatenation and external APIs are unavailable.", "")
	case "new":
		p.Title = "New script"
		if k != "" {
			if d.properties(k) == nil {
				return nil, server.ErrNotFound
			}
			code = scriptStarter(k)
		}
		pages.EditorForm(p.Page, "Check and add", []input{{Name: "name", Label: "File name", Placeholder: "capture.lua", Type: "text", Required: true}, sourceInput(code)})
	case "file":
		if !ok {
			return nil, server.ErrNotFound
		}
		p.row("Edit source", compact(code), studio("scripts", "edit", k))
		p.row("Test with sample data", "Reads a synthetic record and reports proposed creates. Nothing is written.", "")
		p.action("run", "Run sample", "")
		p.action("remove", "Delete script", "Remove this script from the draft?")
	case "edit":
		if !ok {
			return nil, server.ErrNotFound
		}
		pages.EditorForm(p.Page, "Check and save", []input{sourceInput(code)})
	case "test":
		t := e.trial
		if !ok || t == nil || t.name != k || t.revision != e.revision {
			return nil, server.ErrNotFound
		}
		p.Title = "Sample result"
		if len(t.fields) > 0 {
			p.Title = t.title
			pages.EditorForm(p.Page, "Continue sample", t.fields)
			p.action("cancel", "Cancel sample", "")
		} else {
			for _, line := range t.log {
				p.row("Sample", line, "")
			}
			p.row("Back to script", k, studio("scripts", "file", k))
		}
	default:
		return nil, server.ErrNotFound
	}
	return p.Page, nil
}
func sourceInput(code string) input {
	return input{Name: "code", Label: "Lua", Type: "longtext", Value: code, Required: true, Help: "Syntax is checked on save. Run a sample from the script page."}
}
func (e *Editor) scriptSubmit(d Draft, x []string, s *h.Submit) (string, error) {
	k := x[2]
	op := "set"
	switch x[1] {
	case "new":
		k = strings.TrimSuffix(strings.TrimSpace(text(s.Values["name"])), ".lua") + ".lua"
		op = "add"
	case "file", "test":
		if s.Action == "remove" {
			op = "remove"
			break
		}
		var answers []object
		if x[1] == "test" {
			if s.Action == "cancel" {
				e.trial = nil
				return studio("scripts", "file", k), nil
			}
			answers = append(e.trial.answers, s.Values)
		}
		t := &luaTrial{name: k, answers: answers}
		if err := t.run(text(d.result.scripts[k]), d); err != nil {
			return "", err
		}
		e.revision++
		t.revision = e.revision
		e.trial = t
		return studio("scripts", "test", k), nil
	}
	edit := &Setting{Path: []string{"scripts", k}, Operation: op, Value: text(s.Values["code"])}
	d.Changes = append(d.Changes, Change{Kind: "configure", Setting: edit})
	to := studio("scripts", "file", k)
	if op == "remove" {
		to = studio("scripts")
	}
	return to, e.commit(d)
}
