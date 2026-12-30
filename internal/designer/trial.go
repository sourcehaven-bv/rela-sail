//go:build sqlite

package designer

import (
	"context"
	"errors"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"slices"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/ast"
)

// A sample is replayed with prior answers at each prompt. No project, host,
// standard libraries or original records are made available to this VM.
type luaTrial struct {
	name, title    string
	answers        []object
	fields         []input
	log            []string
	revision, step int
}

// Restrict samples to bounded straight-line code with conditional branches.
// In particular disallow loops, closures, jumps, concatenation and table writes.
func sampleStatements(stmts []ast.Stmt) bool {
	for _, s := range stmts {
		switch a := s.(type) {
		case *ast.LocalAssignStmt:
			if !sampleExpressions(a.Exprs...) {
				return false
			}
		case *ast.ReturnStmt:
			if !sampleExpressions(a.Exprs...) {
				return false
			}
		case *ast.FuncCallStmt:
			if !sampleExpressions(a.Expr) {
				return false
			}
		case *ast.IfStmt:
			if !sampleExpressions(a.Condition) || !sampleStatements(a.Then) || !sampleStatements(a.Else) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
func sampleExpressions(args ...ast.Expr) bool {
	for _, arg := range args {
		switch a := arg.(type) {
		case nil, *ast.IdentExpr, *ast.StringExpr, *ast.NumberExpr, *ast.TrueExpr, *ast.FalseExpr, *ast.NilExpr:
		case *ast.AttrGetExpr:
			if !sampleExpressions(a.Object, a.Key) {
				return false
			}
		case *ast.RelationalOpExpr:
			if !sampleExpressions(a.Lhs, a.Rhs) {
				return false
			}
		case *ast.TableExpr:
			for _, f := range a.Fields {
				if !sampleExpressions(f.Key, f.Value) {
					return false
				}
			}
		case *ast.FuncCallExpr:
			if a.Receiver != nil || !sampleExpressions(a.Func) || !sampleExpressions(a.Args...) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
func (t *luaTrial) run(src string, d Draft) error {
	chunk, proto, err := compileScript(t.name, src)
	if err != nil {
		return err
	}
	if !sampleStatements(chunk) {
		return errors.New("this script uses statements outside the sample API")
	}
	l := lua.NewState(lua.Options{SkipOpenLibs: true, CallStackSize: 64, RegistrySize: 2048})
	defer l.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	l.SetContext(ctx)
	rela := l.NewTable()
	flow := l.NewTable()
	l.SetGlobal("rela", rela)
	rela.RawSetString("flow", flow)
	flow.RawSetString("emit", l.NewFunction(t.emit))
	l.SetGlobal("print", l.NewFunction(func(l *lua.LState) int {
		for i := 1; i <= l.GetTop(); i++ {
			t.record(l.Get(i).String())
		}
		return 0
	}))
	rela.RawSetString("get_entity", l.NewFunction(func(l *lua.LState) int {
		if l.CheckString(1) != "SAMPLE" {
			l.Push(lua.LNil)
			return 1
		}
		r := l.NewTable()
		props := l.NewTable()
		props.RawSetString("title", lua.LString("Sample title"))
		r.RawSetString("properties", props)
		r.RawSetString("id", lua.LString("SAMPLE"))
		l.Push(r)
		return 1
	}))
	rela.RawSetString("create_entity", l.NewFunction(func(l *lua.LState) int {
		key := l.CheckString(1)
		fields := d.properties(key)
		if fields == nil {
			l.RaiseError("unknown entity %s", key)
		}
		props := l.CheckTable(2)
		t.record("Would create " + key)
		props.ForEach(func(k, v lua.LValue) {
			if fields[k.String()] == nil {
				l.RaiseError("unknown field %s", k.String())
			}
			t.record(k.String() + " = " + v.String())
		})
		r := l.NewTable()
		r.RawSetString("id", lua.LString("SAMPLE-NEW"))
		r.RawSetString("properties", props)
		l.Push(r)
		return 1
	}))
	l.Push(l.NewFunctionFromProto(proto))
	if err = l.PCall(0, 1, nil); err != nil {
		if len(t.fields) > 0 {
			return nil
		}
		return err
	}
	if v := l.Get(-1); v != lua.LNil && v.Type() != lua.LTTable {
		t.record(v.String())
	}
	if len(t.log) == 0 {
		t.record("Finished without output")
	}
	return nil
}
func (t *luaTrial) record(line string) {
	if len(t.log) < 40 {
		t.log = append(t.log, compact(line))
	}
}
func (t *luaTrial) emit(l *lua.LState) int {
	spec := l.CheckTable(1)
	fields, ok := spec.RawGetString("fields").(*lua.LTable)
	if !ok || spec.RawGetString("type") != lua.LString("form") || fields.Len() < 1 || fields.Len() > 20 || t.step >= 8 {
		l.RaiseError("samples support up to eight forms with 1–20 fields")
	}
	t.title = compact(spec.RawGetString("title").String())
	var inputs []input
	seen := map[string]bool{}
	for i := 1; i <= fields.Len(); i++ {
		f, ok := fields.RawGetInt(i).(*lua.LTable)
		if !ok {
			l.RaiseError("invalid field")
		}
		name, _ := f.RawGetString("name").(lua.LString)
		key := string(name)
		if !designKey.MatchString(key) || seen[key] {
			l.RaiseError("use unique lowercase field keys")
		}
		seen[key] = true
		label, _ := f.RawGetString("label").(lua.LString)
		if label == "" {
			label = name
		}
		field := input{Name: key, Label: compact(string(label)), Required: f.RawGetString("required") == lua.LTrue, Type: "text"}
		switch f.RawGetString("type").String() {
		case "text":
		case "textarea":
			field.Type = "longtext"
		case "select":
			opts, ok := f.RawGetString("options").(*lua.LTable)
			if !ok || opts.Len() < 1 || opts.Len() > 30 {
				l.RaiseError("provide 1–30 options")
			}
			field.Type = "choice"
			for j := 1; j <= opts.Len(); j++ {
				pair, ok := opts.RawGetInt(j).(*lua.LTable)
				if !ok || pair.Len() != 2 {
					l.RaiseError("provide value and label pairs")
				}
				field.Choices = append(field.Choices, baseline.Choice{Value: compact(pair.RawGetInt(1).String()), Label: compact(pair.RawGetInt(2).String())})
			}
		default:
			l.RaiseError("sample forms support text, textarea and select")
		}
		inputs = append(inputs, field)
	}
	if t.step == len(t.answers) {
		t.fields = inputs
		l.RaiseError("waiting for sample input")
	}
	data := l.NewTable()
	for _, f := range inputs {
		v := text(t.answers[t.step][f.Name])
		if len(v) > 2048 || f.Required && strings.TrimSpace(v) == "" {
			l.RaiseError("check %s", f.Label)
		}
		if f.Type == "choice" && v != "" && !slices.ContainsFunc(f.Choices, func(c baseline.Choice) bool { return c.Value == v }) {
			l.RaiseError("unknown choice")
		}
		data.RawSetString(f.Name, lua.LString(v))
	}
	t.step++
	event := l.NewTable()
	event.RawSetString("action", lua.LString("submit"))
	event.RawSetString("data", data)
	l.Push(event)
	return 1
}
