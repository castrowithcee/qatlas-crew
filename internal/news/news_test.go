package news

import (
	"slices"
	"testing"
)

const file = `<!-- note -->

## v1.3.0

### New
- three

## v1.3.0-rc.1
- candidate

## v1.2.0
- two

## v1.1.0
- one
`

func versions(releases []Release) []string {
	var out []string
	for _, r := range releases {
		out = append(out, r.Version)
	}
	return out
}

func TestParse(t *testing.T) {
	got := Parse(file)
	if len(got) != 4 || !slices.Equal(got[0].Lines, []string{"### New", "- three"}) {
		t.Errorf("parsed %q", got)
	}
}

func TestBetween(t *testing.T) {
	tests := []struct {
		after, upto string
		want        []string
	}{
		{"v1.1.0", "v1.3.0", []string{"v1.3.0", "v1.2.0"}}, // skipped versions
		{"v1.3.0-rc.1", "v1.3.0", []string{"v1.3.0"}},
		{"v1.2.0", "v1.3.0-rc.1", []string{"v1.3.0-rc.1"}},
		{"", "v1.2.0", []string{"v1.2.0"}},
		{"v1.3.0", "v1.2.0", nil}, // a step back
		{"v1.2.0", "v1.2.0", nil},
		{"v1.1.0", "dev", nil},
		{"v1.3.0", "v9.0.0", nil}, // no text for it
	}
	for _, tt := range tests {
		if got := versions(Between(Parse(file), tt.after, tt.upto)); !slices.Equal(got, tt.want) {
			t.Errorf("after %q up to %q: %q, want %q", tt.after, tt.upto, got, tt.want)
		}
	}
}

func TestOwnFile(t *testing.T) {
	own := Parse(Text)
	if len(own) == 0 {
		t.Fatal("no releases")
	}
	for _, r := range own {
		if _, ok := parse(r.Version); !ok || len(r.Lines) == 0 {
			t.Errorf("section %q has no version tag or no text", r.Version)
		}
	}
}
