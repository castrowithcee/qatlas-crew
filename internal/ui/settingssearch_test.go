package ui

import (
	"slices"
	"strconv"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The table is what decides which settings there are, so that a new one is covered too.
func TestEverySettingIsExplainedAndFound(t *testing.T) {
	f, _ := startSettings(t, wide, 30, "format: 1\n")
	f.press("ctrl+b", "s")
	p := f.page()
	count := 0
	for _, s := range settingsSections {
		if s.load != nil {
			continue // machines and integrations are not settings of the file
		}
		for _, it := range s.items(f.model, p) {
			count++
			if it.label == "" || it.hint == "" {
				t.Errorf("%s: %q has no name or explanation", s.name, it.label)
			}
			for _, words := range []string{it.label, it.hint, s.name + " " + it.label} {
				p.query = newRenaming(words)
				p.search(f.model)
				if !slices.ContainsFunc(p.found(f.model), func(hit settingsItem) bool { return hit.label == it.label }) {
					t.Errorf("%s: %q is not found by %q", s.name, it.label, words)
				}
			}
		}
	}
	if count < 40 {
		t.Fatalf("only %d settings in the table", count)
	}
}

// heads are the sections of the matches.
func (f *fixture) heads() (out []string) {
	for _, it := range f.page().layout(f.model).items {
		if it.head {
			out = append(out, it.label)
		}
	}
	return out
}

// control is the number of the first control of the match with label, or with the button label.
func (f *fixture) control(label string) int {
	f.t.Helper()
	n := 0
	for _, it := range f.page().layout(f.model).items {
		if len(it.controls) > 0 && (it.label == label || it.controls[0].label == label) {
			return n
		}
		n += len(it.controls)
	}
	f.t.Fatalf("no control %q", label)
	return 0
}

func TestSettingsSearch(t *testing.T) {
	f, path := startSettings(t, wide, 30, "format: 1\n")
	f.press("ctrl+b", "s", "ctrl+f")
	f.typeText("least width")
	if got := f.heads(); !slices.Equal(got, []string{"Sidebar", "Tabs"}) {
		t.Errorf("matches in %q", got)
	}
	f.snapshot("settings_search")

	f.press("esc") // clears the search first
	if p := f.page(); p.searching() {
		t.Error("esc did not clear the search")
	}
	f.typeText("zzz")
	if got := f.heads(); got != nil {
		t.Errorf("matches in %q", got)
	}
	f.press("esc", "esc")
	if f.model.pop != nil {
		t.Fatal("esc did not close the settings")
	}

	f.press("ctrl+b", "s")
	f.on("settingsearch")
	f.typeText("ssh")
	if got := f.heads(); !slices.Equal(got, []string{"Terminal", "Machines"}) {
		t.Errorf("matches in %q", got)
	}
	f.on("setting:" + strconv.Itoa(f.control("Own options for ssh"))) // changed where it is found
	f.settle()
	f.wantFile(path, "format: 1\nssh_options: false\n")
	f.on("setting:" + strconv.Itoa(f.control("Open Machines")))
	f.settle()
	if p := f.page(); p.searching() || settingsSections[p.section].name != sectionMachines {
		t.Errorf("section %d, searching %t", p.section, p.searching())
	}

	// By keyboard alone: into the match and back up into the field.
	f.press("ctrl+f")
	f.typeText("copy on")
	f.press("enter", "space")
	f.wantFile(path, "format: 1\nssh_options: false\ncopy_on_select: false\n")
	f.press("up")
	if p := f.page(); !p.inSearch {
		t.Error("up did not reach the field")
	}
}

func TestSettingsLowAndSearchNarrow(t *testing.T) {
	f, _ := startSettings(t, wide, 12, "format: 1\n")
	f.press("ctrl+b", "s")
	if p := f.page(); p.layout(f.model).search.Height != 1 {
		t.Error("a low window has a frame around the search field")
	}
	f.snapshot("settings_low")

	f, _ = startSettings(t, 40, 24, "format: 1\n")
	f.line("do:settings")
	if f.page().layout(f.model).search.Height != look.SearchHeight {
		t.Error("no frame")
	}
	f.on("settingsearch")
	f.typeText("sound")
	f.snapshot("settings_search_narrow")
}
