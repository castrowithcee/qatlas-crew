package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// visible escapes what could act on a terminal: control characters, line
// separators and marks that reorder text. Runes in keep stay as they are.
func visible(s, keep string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case strings.ContainsRune(keep, r):
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case unicode.IsControl(r) && r < 0x100:
			fmt.Fprintf(&b, `\x%02x`, r)
		case unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029':
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// visibleStyled is visible for the text of a pane, with its line breaks, tabs
// and the sequences for colors and styles.
func visibleStyled(s string) string {
	var b strings.Builder
	at := 0
	for _, m := range api.StyleSequence.FindAllStringIndex(s, -1) {
		b.WriteString(visible(s[at:m[0]], "\n\t") + s[m[0]:m[1]])
		at = m[1]
	}
	b.WriteString(visible(s[at:], "\n\t"))
	return b.String()
}

// write writes a result in the chosen format. JSON keeps strings as they are,
// every other format gets them escaped.
func (c *control) write(result output.Result) error {
	format := c.program.Format()
	if format != output.FormatJSON {
		switch r := result.(type) {
		case output.Collection:
			for _, row := range r.Rows {
				for k, v := range row {
					row[k] = escaped(v)
				}
			}
		case output.Object:
			for i := range r.Fields {
				r.Fields[i].Value = escaped(r.Fields[i].Value)
			}
		}
	}
	return output.Encode(c.stdout, format, result)
}

func escaped(v any) any {
	if s, ok := v.(string); ok {
		return visible(s, "")
	}
	return v
}

// writeObject writes a result of a method as an object with one field for each
// member, or as JSON if one is not a plain value.
func (c *control) writeObject(v reflect.Value) error {
	var obj output.Object
	for _, f := range api.Fields(v.Type()) {
		m := v.FieldByNameFunc(func(name string) bool {
			sf, _ := v.Type().FieldByName(name)
			tag, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
			return tag == f.Name
		})
		var value any
		switch m.Kind() {
		case reflect.String:
			value = m.String()
		case reflect.Bool:
			value = m.Bool()
		case reflect.Int, reflect.Int64:
			value = m.Int()
		case reflect.Uint64:
			value = m.Uint()
		default:
			return writeJSON(c.stdout, v.Interface())
		}
		obj.Fields = append(obj.Fields, output.Field{Name: f.Name, Value: value})
	}
	return c.write(obj)
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
