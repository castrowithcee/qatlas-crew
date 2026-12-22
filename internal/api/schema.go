package api

import (
	"reflect"
	"slices"
	"strings"
)

// Field is a member of a struct as JSON sees it.
type Field struct {
	Name     string
	Doc      string // empty if fieldDocs lacks it
	Key      string // of fieldDocs
	Type     reflect.Type
	Optional bool
}

// Fields returns the members of the struct type t, with those of embedded
// structs in their place.
func Fields(t reflect.Type) []Field {
	var out []Field
	for i := range t.NumField() {
		f := t.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch {
		case f.Anonymous && name == "":
			out = append(out, Fields(f.Type)...)
		case f.IsExported() && name != "-":
			if name == "" {
				name = f.Name
			}
			key := t.String() + "." + name
			optional := slices.Contains(strings.Split(opts, ","), "omitempty")
			out = append(out, Field{Name: name, Doc: fieldDocs[key], Key: key, Type: f.Type, Optional: optional})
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
		return map[string]any{"type": "array", "items": schema(t.Elem(), seen)}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": schema(t.Elem(), seen)}
	case reflect.Struct:
		return object(t, seen)
	}
	return map[string]any{}
}

func object(t reflect.Type, seen []reflect.Type) map[string]any {
	out := map[string]any{"type": "object"}
	if slices.Contains(seen, t) {
		return out
	}
	seen = append(seen, t)
	props, required := map[string]any{}, []string{}
	for _, f := range Fields(t) {
		p := schema(f.Type, seen)
		p["description"] = f.Doc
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
