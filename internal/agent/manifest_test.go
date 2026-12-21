package agent

import (
	"fmt"
	"strings"
	"testing"
)

// The validation cases are those of herdr's manifest tests.

func TestManifestValidationRejects(t *testing.T) {
	deep := `id = "codex"
[[rules]]
id = "deep"
state = "idle"
contains = ["ready"]
all = [` + strings.Repeat(`{ contains = ["x"], all = [`, 9) + `{ contains = ["9"] }` + strings.Repeat(`] }`, 9) + `]
`
	var many strings.Builder
	many.WriteString("id = \"codex\"\n")
	for i := 0; i < 129; i++ {
		fmt.Fprintf(&many, "[[rules]]\nid = \"rule_%d\"\nstate = \"idle\"\ncontains = [\"ready\"]\n", i)
	}
	matchers := strings.TrimSuffix(strings.Repeat(`"m", `, 33), ", ")
	long := strings.Repeat("a", 513)
	for name, content := range map[string]string{
		"unknown field":      "id = \"codex\"\n[[rules]]\nid = \"typo\"\nstate = \"working\"\ncontain = [\"Working\"]\n",
		"unknown top field":  "id = \"codex\"\nextra = 1\n[[rules]]\nid = \"a\"\ncontains = [\"x\"]\n",
		"unknown gate field": "id = \"codex\"\n[[rules]]\nid = \"a\"\nany = [{ contains = [\"x\"], bogus = 1 }]\n",
		"no rules":           "id = \"codex\"\n",
		"no matcher":         "id = \"codex\"\n[[rules]]\nid = \"empty\"\nstate = \"working\"\n",
		"only not":           "id = \"codex\"\n[[rules]]\nid = \"a\"\nnot = [{ contains = [\"x\"] }]\n",
		"empty not gate":     "id = \"codex\"\n[[rules]]\nid = \"a\"\ncontains = [\"x\"]\nnot = [{}]\n",
		"empty id":           "id = \"codex\"\n[[rules]]\nid = \" \"\ncontains = [\"x\"]\n",
		"bad state":          "id = \"codex\"\n[[rules]]\nid = \"a\"\nstate = \"busy\"\ncontains = [\"x\"]\n",
		"bad region":         "id = \"codex\"\n[[rules]]\nid = \"a\"\nregion = \"after_last_promt_marker\"\ncontains = [\"x\"]\n",
		"bad regex":          "id = \"codex\"\n[[rules]]\nid = \"a\"\nregex = [\"[\"]\n",
		"bad nested regex":   "id = \"codex\"\n[[rules]]\nid = \"a\"\nany = [{ line_regex = [\"[\"] }]\n",
		"bad version":        "id = \"codex\"\nversion = \"1.x\"\n[[rules]]\nid = \"a\"\ncontains = [\"x\"]\n",
		"skip needs unknown": "id = \"codex\"\n[[rules]]\nid = \"a\"\nstate = \"idle\"\nskip_state_update = true\ncontains = [\"menu\"]\n",
		"skip with visible":  "id = \"codex\"\n[[rules]]\nid = \"a\"\nstate = \"unknown\"\nskip_state_update = true\nvisible_blocker = true\ncontains = [\"menu\"]\n",
		"too many rules":     many.String(),
		"too deep":           deep,
		"too many matchers":  "id = \"codex\"\n[[rules]]\nid = \"a\"\ncontains = [" + matchers + "]\n",
		"matcher too long":   "id = \"codex\"\n[[rules]]\nid = \"a\"\ncontains = [\"" + long + "\"]\n",
		"top lines engine 2": "id = \"codex\"\nversion = \"1\"\nmin_engine_version = 2\n[[rules]]\nid = \"a\"\nregion = \" top_non_empty_lines(1) \"\ncontains = [\"x\"]\n",
	} {
		if _, err := ParseManifest(content); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestManifestValidationAccepts(t *testing.T) {
	for name, content := range map[string]string{
		"minimal":   "id = \"codex\"\n[[rules]]\nid = \"a\"\ncontains = [\"x\"]\n",
		"top lines": "id = \"codex\"\nmin_engine_version = 3\n[[rules]]\nid = \"a\"\nregion = \"top_non_empty_lines(2)\"\ncontains = [\"x\"]\n",
		"not only inside": "id = \"codex\"\n[[rules]]\nid = \"a\"\ncontains = [\"x\"]\n" +
			"not = [{ not = [{ contains = [\"y\"] }] }]\n",
		"max depth": "id = \"codex\"\n[[rules]]\nid = \"a\"\ncontains = [\"x\"]\nall = [" +
			strings.Repeat(`{ contains = ["x"], all = [`, 7) + `{ contains = ["8"] }` + strings.Repeat(`] }`, 7) + "]\n",
	} {
		if _, err := ParseManifest(content); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRegionNames(t *testing.T) {
	for _, region := range []string{"whole_recent", "bottom_lines(2)", "bottom_non_empty_lines(+3)", "top_non_empty_lines(1)", "top_non_empty_lines(65535)", "osc_title"} {
		if !validRegion(region) {
			t.Errorf("%q rejected", region)
		}
	}
	for _, region := range []string{"", "bottom_lines", "bottom_lines()", "bottom_lines(x)", "bottom_lines(-1)", "top_non_empty_lines(0)", "top_non_empty_lines(01)",
		"top_non_empty_lines(+1)", "top_non_empty_lines(65536)", "top_non_empty_lines(999999999999999999999999)"} {
		if validRegion(region) {
			t.Errorf("%q accepted", region)
		}
	}
}
