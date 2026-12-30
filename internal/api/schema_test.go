package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/jsonschema"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

const schemaFile = "../../api/qcrew-api.schema.json"

// TestSchemaFile keeps the published file that of the code. "just snap-update"
// rewrites it, but not over an incompatible change of the same version.
func TestSchemaFile(t *testing.T) {
	want, err := NewDocument().Encode()
	if err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(schemaFile)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		t.Fatal(err)
	}
	if string(old) == string(want) {
		return
	}
	if !missing {
		if broken := incompatible(t, old, want); broken != nil {
			t.Fatalf("the change is not compatible, raise api.SchemaVersion:\n%s", strings.Join(broken, "\n"))
		}
	}
	if os.Getenv("QCREW_SNAP_UPDATE") == "" {
		t.Fatalf("%s is out of date, run 'just snap-update'", schemaFile)
	}
	if err := os.WriteFile(schemaFile, want, 0o644); err != nil {
		t.Fatal(err)
	}
}

// incompatible lists what breaks a peer of the old document, nil if the version
// of the new one is higher.
func incompatible(t *testing.T, old, new []byte) []string {
	t.Helper()
	var a, b map[string]any
	if err := json.Unmarshal(old, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(new, &b); err != nil {
		t.Fatal(err)
	}
	if b["schema_version"].(float64) > a["schema_version"].(float64) {
		return nil
	}
	var c comparison
	c.document(a, b)
	return c.broken
}

type comparison struct{ broken []string }

func (c *comparison) add(format string, a ...any) {
	c.broken = append(c.broken, fmt.Sprintf(format, a...))
}

// named indexes a list of the document by a member of its entries.
func named(list any, key string) map[string]map[string]any {
	out := map[string]map[string]any{}
	entries, _ := list.([]any)
	for _, e := range entries {
		m := e.(map[string]any)
		out[m[key].(string)] = m
	}
	return out
}

// entries reports the names of old that new lacks and returns the pairs of
// those that stay.
func (c *comparison) entries(what string, old, new any, key string) map[string][2]map[string]any {
	a, b, out := named(old, key), named(new, key), map[string][2]map[string]any{}
	for _, name := range slices.Sorted(maps.Keys(a)) {
		if b[name] == nil {
			c.add("%s %s is gone", what, name)
			continue
		}
		out[name] = [2]map[string]any{a[name], b[name]}
	}
	return out
}

func (c *comparison) document(a, b map[string]any) {
	pa, pb := a["protocol"].(map[string]any), b["protocol"].(map[string]any)
	if pb["min_version"].(float64) > pa["min_version"].(float64) {
		c.add("protocol: a higher min_version")
	}
	c.entries("capability", pa["capabilities"], pb["capabilities"], "name")
	c.entries("event", a["events"], b["events"], "name")
	c.entries("error code", a["errors"], b["errors"], "name")
	c.schema("event_data", a["event_data"], b["event_data"], false)
	ma, mb := a["messages"].(map[string]any), b["messages"].(map[string]any)
	for _, kind := range slices.Sorted(maps.Keys(ma)) {
		c.schema("message "+kind, ma[kind], mb[kind], kind == "request" || kind == "hello")
	}
	for name, m := range c.entries("method", a["methods"], b["methods"], "name") {
		if m[0]["view"] != m[1]["view"] && m[1]["view"] != nil {
			c.add("%s: another need for a view", name)
		}
		args := m[0]["args"]
		if args == nil && m[1]["args"] != nil {
			args = map[string]any{"type": "object"}
		}
		if args != nil {
			c.schema(name+" args", args, m[1]["args"], true)
		}
		if m[0]["result"] != nil {
			c.schema(name+" result", m[0]["result"], m[1]["result"], false)
		}
	}
}

func typeOf(s map[string]any) string {
	if any_, ok := s["anyOf"].([]any); ok {
		var out []string
		for _, e := range any_ {
			out = append(out, typeOf(e.(map[string]any)))
		}
		return strings.Join(out, "|")
	}
	name, _ := s["type"].(string)
	return name
}

// inner is the schema that may hold the parts of one that also allows null.
func inner(s map[string]any) map[string]any {
	if any_, ok := s["anyOf"].([]any); ok {
		return any_[0].(map[string]any)
	}
	return s
}

func strs(v any) (out []string) {
	list, _ := v.([]any)
	for _, e := range list {
		out = append(out, e.(string))
	}
	return out
}

// schema compares the schema of a value a peer sends to the server (input) or
// gets from it.
func (c *comparison) schema(at string, old, new any, input bool) {
	a, _ := old.(map[string]any)
	b, ok := new.(map[string]any)
	if !ok {
		c.add("%s is gone", at)
		return
	}
	if typeOf(a) != typeOf(b) {
		c.add("%s: type %q is now %q", at, typeOf(a), typeOf(b))
		return
	}
	a, b = inner(a), inner(b)
	was, is := strs(a["enum"]), strs(b["enum"])
	if input && was == nil && is != nil {
		c.add("%s: only certain values are allowed now", at)
	}
	for _, v := range was {
		if is != nil && !slices.Contains(is, v) {
			c.add("%s: the value %q is gone", at, v)
		}
	}
	c.required(at, strs(a["required"]), strs(b["required"]), input)
	pa, _ := a["properties"].(map[string]any)
	pb, _ := b["properties"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(pa)) {
		c.schema(at+"."+name, pa[name], pb[name], input)
	}
	for _, part := range []string{"items", "additionalProperties"} {
		if a[part] != nil {
			c.schema(at+"."+part, a[part], b[part], input)
		}
	}
}

// required reports what a sender must give anew, or a reader can no longer count on.
func (c *comparison) required(at string, old, new []string, input bool) {
	if !input {
		old, new = new, old
	}
	for _, name := range new {
		if !slices.Contains(old, name) {
			c.add("%s: %s changed whether it is always there", at, name)
		}
	}
}

func TestIncompatibleChanges(t *testing.T) {
	base, err := NewDocument().Encode()
	if err != nil {
		t.Fatal(err)
	}
	changed := func(change func(d *Document)) []byte {
		var d Document
		if err := json.Unmarshal(base, &d); err != nil {
			t.Fatal(err)
		}
		change(&d)
		b, err := d.Encode()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	method := func(d *Document, name string) *MethodSchema {
		i := slices.IndexFunc(d.Methods, func(m MethodSchema) bool { return m.Name == name })
		return &d.Methods[i]
	}
	props := func(s map[string]any) map[string]any { return s["properties"].(map[string]any) }
	breaks := map[string]func(d *Document){
		"method gone": func(d *Document) { d.Methods = d.Methods[1:] },
		"event gone":  func(d *Document) { d.Events = d.Events[1:] },
		"error gone":  func(d *Document) { d.Errors = d.Errors[1:] },
		"field gone":  func(d *Document) { delete(props(d.EventData), "text") },
		"type": func(d *Document) {
			props(d.EventData)["code"] = map[string]any{"type": "string"}
		},
		"value gone": func(d *Document) {
			props(method(d, MethodPaneRead).Args)["source"].(map[string]any)["enum"] = []any{SourceScreen}
		},
		"new required argument": func(d *Document) {
			method(d, MethodPaneRead).Args["required"] = []any{"pane", "lines"}
		},
		"result may be missing": func(d *Document) { delete(method(d, MethodPaneRead).Result, "required") },
	}
	for name, change := range breaks {
		next := changed(change)
		if len(incompatible(t, base, next)) == 0 {
			t.Errorf("%s: not reported", name)
		}
		higher := changed(func(d *Document) { change(d); d.SchemaVersion++ })
		if got := incompatible(t, base, higher); got != nil {
			t.Errorf("%s with a new version: %v", name, got)
		}
	}
	added := changed(func(d *Document) {
		d.Methods = append(d.Methods, MethodSchema{Name: "new.method"})
		d.Events = append(d.Events, Entry{Name: "new.event"})
		d.Errors = append(d.Errors, Entry{Name: "new_code"})
		props(d.EventData)["new"] = map[string]any{"type": "string"}
		props(method(d, MethodPaneRead).Args)["new"] = map[string]any{"type": "string"}
	})
	if got := incompatible(t, base, added); got != nil {
		t.Errorf("additions: %v", got)
	}
}

// declared returns the string constants of the packages that make up the
// protocol, by their names, and the literal error codes.
func declared(t *testing.T) (consts map[string]string, codes []string) {
	t.Helper()
	consts = map[string]string{}
	var files []string
	for _, dir := range []string{".", "../state", "../proto", "../server"} {
		found, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(found) == 0 {
			t.Fatalf("no files in %s: %v", dir, err)
		}
		files = append(files, found...)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ValueSpec:
				for i, id := range x.Names {
					if i < len(x.Values) {
						if v, ok := literal(x.Values[i]); ok {
							consts[id.Name] = v
						}
					}
				}
			case *ast.KeyValueExpr:
				if key, ok := x.Key.(*ast.Ident); ok && key.Name == "Code" {
					if v, ok := literal(x.Value); ok {
						codes = append(codes, v)
					}
				}
			}
			return true
		})
	}
	return consts, codes
}

func literal(e ast.Expr) (string, bool) {
	l, ok := e.(*ast.BasicLit)
	if !ok || l.Kind != token.STRING {
		return "", false
	}
	v, err := strconv.Unquote(l.Value)
	return v, err == nil
}

// TestSchemaIsComplete finds what the code declares and the schema lacks, by
// the names of the constants: Method, Ev or Event, Code and Cap.
func TestSchemaIsComplete(t *testing.T) {
	d := NewDocument()
	listed := map[string]map[string]bool{"Method": {}, "Event": {}, "Code": {}, "Cap": {}}
	for _, m := range d.Methods {
		listed["Method"][m.Name] = true
	}
	for kind, entries := range map[string][]Entry{"Event": d.Events, "Code": d.Errors, "Cap": d.Protocol.Capabilities} {
		for _, e := range entries {
			if listed[kind][e.Name] || e.Summary == "" {
				t.Errorf("%s: listed twice or without Summary", e.Name)
			}
			listed[kind][e.Name] = true
		}
	}
	consts, codes := declared(t)
	prefix := regexp.MustCompile(`^(Method|Event|Ev|Code|Cap)[A-Z]`)
	found := map[string]int{}
	for name, value := range consts {
		m := prefix.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		kind := m[1]
		if kind == "Ev" {
			kind = "Event"
		}
		found[kind]++
		if !listed[kind][value] {
			t.Errorf("%s = %q is missing in the schema, list it in catalog.go or table.go", name, value)
		}
	}
	for kind := range listed {
		if found[kind] == 0 {
			t.Errorf("the scan found no %s constants", kind)
		}
	}
	for _, code := range codes {
		if !listed["Code"][code] {
			t.Errorf("error code %q is missing in the schema", code)
		}
	}
}

// TestSchemaIsValid checks every schema in the document with the checker the
// kit uses, and that every set of values belongs to a field.
func TestSchemaIsValid(t *testing.T) {
	d := NewDocument()
	all := []map[string]any{d.EventData}
	for _, s := range d.Messages {
		all = append(all, s.(map[string]any))
	}
	for _, m := range d.Methods {
		all = append(all, m.Args, m.Result)
	}
	for _, s := range all {
		if s == nil {
			continue
		}
		raw, err := json.Marshal(s)
		if err == nil {
			err = jsonschema.CheckSchema(raw)
		}
		if err != nil {
			t.Errorf("%v: %s", err, raw)
		}
	}
	for _, v := range []any{Event{}, proto.Hello{}, proto.Error{}, SudoShared{}} {
		for _, key := range undocumented(reflect.TypeOf(v), map[reflect.Type]bool{}) {
			t.Errorf("add fieldDocs[%q]", key)
		}
	}
	for key := range values {
		if fieldDocs[key] == "" {
			t.Errorf("values[%q] names no documented field", key)
		}
	}
}
