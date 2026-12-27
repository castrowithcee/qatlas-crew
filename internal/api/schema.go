package api

import (
	"reflect"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Field is a member of a struct as JSON sees it.
type Field struct {
	Name     string
	Doc      string // empty if fieldDocs lacks it
	Key      string // of fieldDocs
	Type     reflect.Type
	Optional bool
	Index    []int // of reflect.Value.FieldByIndex
}

// Fields returns the members of the struct type t, with those of embedded
// structs in their place.
func Fields(t reflect.Type) []Field {
	if t == reflect.TypeFor[state.Tab]() { // it writes itself as another type
		t = reflect.TypeFor[state.TabJSON]()
	}
	var out []Field
	for i := range t.NumField() {
		f := t.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch {
		case f.Anonymous && name == "":
			for _, e := range Fields(f.Type) {
				e.Index = append([]int{i}, e.Index...)
				out = append(out, e)
			}
		case f.IsExported() && name != "-":
			if name == "" {
				name = f.Name
			}
			key := t.String() + "." + name
			optional := slices.Contains(strings.Split(opts, ","), "omitempty")
			out = append(out, Field{Name: name, Doc: fieldDocs[key], Key: key, Type: f.Type, Optional: optional,
				Index: f.Index})
		}
	}
	return out
}

// Schema returns the JSON Schema of the type of v, nil for nil. A type that
// contains itself appears as a plain object the second time.
func Schema(v any) map[string]any {
	if v == nil {
		return nil
	}
	return schema(reflect.TypeOf(v), nil)
}

func schema(t reflect.Type, seen []reflect.Type) map[string]any {
	switch t.Kind() {
	case reflect.Pointer:
		return schema(t.Elem(), seen)
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return map[string]any{"type": "integer"}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return map[string]any{"type": "integer", "minimum": 0}
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return map[string]any{"type": "string"} // base64
		}
		return map[string]any{"type": "array", "items": entry(t.Elem(), seen)}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": entry(t.Elem(), seen)}
	case reflect.Struct:
		return object(t, seen)
	}
	return map[string]any{}
}

// entry is the schema of the entries of a slice or map. A pointer to a plain value is there to allow null.
func entry(t reflect.Type, seen []reflect.Type) map[string]any {
	if t.Kind() == reflect.Pointer && t.Elem().Kind() != reflect.Struct {
		return orNull(schema(t, seen))
	}
	return schema(t, seen)
}

func orNull(s map[string]any) map[string]any {
	return map[string]any{"anyOf": []any{s, map[string]any{"type": "null"}}}
}

// field is the schema of a member of a struct. A member that is always written
// may be null if Go can leave it unset.
func field(f Field, seen []reflect.Type) map[string]any {
	p := schema(f.Type, seen)
	if allowed := values[f.Key]; allowed != nil {
		at := p
		for _, inner := range []string{"items", "additionalProperties"} {
			if e, ok := p[inner].(map[string]any); ok {
				at = e
			}
		}
		at["enum"] = allowed
	}
	if k := f.Type.Kind(); !f.Optional && (k == reflect.Slice || k == reflect.Map || k == reflect.Pointer) {
		p = orNull(p)
	}
	p["description"] = f.Doc
	return p
}

func object(t reflect.Type, seen []reflect.Type) map[string]any {
	out := map[string]any{"type": "object"}
	if slices.Contains(seen, t) {
		return out
	}
	seen = append(seen, t)
	props, required := map[string]any{}, []string{}
	for _, f := range Fields(t) {
		p := field(f, seen)
		props[f.Name] = p
		if !f.Optional {
			required = append(required, f.Name)
		}
	}
	out["properties"] = props
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}
