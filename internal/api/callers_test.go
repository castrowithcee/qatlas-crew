package api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// methodConstants maps the names of the method constants to their values.
func methodConstants(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for pkg, dir := range map[string]string{"api": ".", "proto": "../proto"} {
		for _, f := range parseSources(t, dir) {
			ast.Inspect(f, func(n ast.Node) bool {
				spec, ok := n.(*ast.ValueSpec)
				if !ok || len(spec.Values) != len(spec.Names) {
					return true
				}
				for i, name := range spec.Names {
					lit, ok := spec.Values[i].(*ast.BasicLit)
					if ok && strings.HasPrefix(name.Name, "Method") {
						out[pkg+"."+name.Name], _ = strconv.Unquote(lit.Value)
					}
				}
				return true
			})
		}
	}
	return out
}

func parseSources(t *testing.T, dir string) (files []*ast.File) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no sources in %s: %v", dir, err)
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	return files
}

// request returns the method argument of a call that sends a request from the
// client or the interface.
func request(call *ast.CallExpr) (ast.Expr, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}
	switch recv := sel.X.(type) {
	case *ast.Ident: // the client calling itself
		if recv.Name != "c" {
			return nil, false
		}
	case *ast.SelectorExpr: // m.client
		if recv.Sel.Name != "client" {
			return nil, false
		}
	default:
		return nil, false
	}
	switch sel.Sel.Name {
	case "Call", "Send", "Act", "Ask":
		return call.Args[0], true
	case "SendLatest":
		return call.Args[1], true
	}
	return nil, false
}

// Every action of the interface is a method of the table.
func TestInterfaceCallsOnlyListedMethods(t *testing.T) {
	values, listed := methodConstants(t), map[string]bool{}
	for _, m := range Methods {
		listed[m.Name] = true
	}
	found := 0
	for _, dir := range []string{"../client", "../ui"} {
		for _, f := range parseSources(t, dir) {
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				arg, ok := request(call)
				if !ok {
					return true
				}
				name := ""
				switch a := arg.(type) {
				case *ast.Ident:
					name = a.Name
				case *ast.SelectorExpr:
					if x, ok := a.X.(*ast.Ident); ok {
						name = x.Name + "." + a.Sel.Name
					}
				}
				if name == "method" || name == "l.method" { // passed on
					return true
				}
				found++
				if !listed[values[name]] {
					t.Errorf("%s calls %q, which is no method of Methods", dir, name)
				}
				return true
			})
		}
	}
	if found < 10 {
		t.Fatalf("found only %d requests, the check does not see them any more", found)
	}
}
