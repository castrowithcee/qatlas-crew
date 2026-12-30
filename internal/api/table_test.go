package api

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/jsonschema"
)

// undocumented returns the keys of fieldDocs that t lacks.
func undocumented(t reflect.Type, seen map[reflect.Type]bool) (missing []string) {
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map:
		return undocumented(t.Elem(), seen)
	case reflect.Struct:
		if seen[t] {
			return nil
		}
		seen[t] = true
		for _, f := range Fields(t) {
			if f.Doc == "" {
				missing = append(missing, f.Key)
			}
			missing = append(missing, undocumented(f.Type, seen)...)
		}
	}
	return missing
}

func TestMethodTable(t *testing.T) {
	names, paths := map[string]bool{}, map[string]bool{}
	for _, m := range Methods {
		if names[m.Name] || m.Summary == "" {
			t.Errorf("%s: listed twice or without Summary", m.Name)
		}
		names[m.Name] = true
		for _, v := range []any{m.Args, m.Result} {
			if v == nil {
				continue
			}
			for _, key := range undocumented(reflect.TypeOf(v), map[reflect.Type]bool{}) {
				t.Errorf("%s: add fieldDocs[%q] in docs.go", m.Name, key)
			}
			raw, err := json.Marshal(Schema(v))
			if err == nil {
				err = jsonschema.CheckSchema(raw)
			}
			if err != nil {
				t.Errorf("%s: schema of %T: %v", m.Name, v, err)
			}
		}
		if c := m.Command; c != nil {
			checkCommand(t, m, paths)
		}
	}
}

func checkCommand(t *testing.T, m Method, paths map[string]bool) {
	t.Helper()
	c := m.Command
	if paths[c.Path] != c.Variant || c.Path == "" || c.Example == "" || (c.IDField == "") != (c.Target == "") {
		t.Errorf("%s: command needs a path of its own, an Example, and Target with IDField", m.Name)
	}
	paths[c.Path] = true
	fields := map[string]bool{}
	if m.Args != nil {
		for _, f := range Fields(reflect.TypeOf(m.Args)) {
			fields[f.Name] = true
		}
	}
	named := append([]string{c.IDField}, c.Required...)
	named = append(append(named, c.Args...), c.OneOf...)
	for name := range c.IDFlags {
		named = append(named, name)
	}
	for _, name := range named {
		if name != "" && !fields[name] {
			t.Errorf("%s: the command names the field %q, which the arguments lack", m.Name, name)
		}
	}
}

// No command, and so no script, has a way to the rights of root.
func TestNoCommandReachesSudo(t *testing.T) {
	found := 0
	for _, m := range Methods {
		sudo := strings.HasPrefix(m.Name, "files.sudo.")
		if m.Args != nil {
			sudo = sudo || slices.ContainsFunc(Fields(reflect.TypeOf(m.Args)), func(f Field) bool { return f.Name == "sudo" })
		}
		if !sudo {
			continue
		}
		found++
		if m.Command != nil || m.UsedBy != "" {
			t.Errorf("%s has a command", m.Name)
		}
	}
	if found != 22 {
		t.Errorf("found %d methods with sudo", found)
	}
}
