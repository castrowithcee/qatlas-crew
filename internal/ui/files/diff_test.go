package files

import (
	"strings"
	"testing"
)

func TestDiffLines(t *testing.T) {
	big := make([]string, 3*maxDiff)
	other := make([]string, 3*maxDiff)
	for i := range big {
		big[i], other[i] = "a", "b"
	}
	for name, c := range map[string]struct {
		from, to []string
		want     string
	}{
		"same":           {[]string{"a", "b"}, []string{"a", "b"}, "  "},
		"change":         {[]string{"a", "b", "c"}, []string{"a", "x", "c"}, " -+ "},
		"insert":         {[]string{"a", "c"}, []string{"a", "b", "c"}, " + "},
		"remove":         {[]string{"a", "b", "c"}, []string{"a", "c"}, " - "},
		"ends":           {[]string{"a", "b", "c", "d"}, []string{"b", "c", "e"}, "-  -+"},
		"empty":          {nil, []string{"a"}, "+"},
		"over the limit": {big, other, strings.Repeat("-", len(big)) + strings.Repeat("+", len(other))},
	} {
		var got strings.Builder
		var from, to []string
		for _, l := range diffLines(c.from, c.to) {
			got.WriteByte(l.sign)
			if l.sign != '+' {
				from = append(from, l.text)
			}
			if l.sign != '-' {
				to = append(to, l.text)
			}
		}
		if got.String() != c.want || strings.Join(from, "\n") != strings.Join(c.from, "\n") ||
			strings.Join(to, "\n") != strings.Join(c.to, "\n") {
			t.Errorf("%s: %q", name, got.String())
		}
	}
}
