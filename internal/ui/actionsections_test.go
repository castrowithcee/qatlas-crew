package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

var alwaysIDs = []string{"do:goto", "do:snippets", "do:all_files", "do:settings", "do:help", "do:detach"}

// sections checks what is listed while nothing is typed.
func (f *fixture) sections(here ...string) {
	f.t.Helper()
	if got, want := f.actions(""), append(here, alwaysIDs...); !slices.Equal(got, want) {
		f.t.Errorf("listed %q, want %q", got, want)
	}
	var heads []string
	for _, r := range f.goList().layout(f.model).rows {
		if r.id == "" {
			heads = append(heads, strings.TrimSpace(r.spans[0].text))
		}
	}
	if !slices.Equal(heads, []string{hereGroup, alwaysGroup}) {
		f.t.Errorf("headings %q", heads)
	}
	f.press("esc")
}

var paneHere = []string{"do:split_vertical", "do:split_horizontal", "do:copy_mode", "do:edit_scrollback",
	"do:clear_pane", "do:new_tab", "do:new_agent", "do:rename_pane", "do:rename_tab", "do:close_pane"}

func TestSectionsOfATerminal(t *testing.T) {
	f := start(t, wide, 60, onePane)
	f.sections(paneHere...)
	g := start(t, wide, 60, inGroups("2_below"))
	g.sections(slices.Insert(slices.Clone(paneHere), 2, "do:zoom", "do:resize_mode", "do:even_panes")...)
}

func TestSectionsOfAnAgent(t *testing.T) {
	f, _ := claude(t, wide, 60)
	f.sections(append([]string{"prompt"}, paneHere...)...)
}

func TestSectionsOfTheAreas(t *testing.T) {
	for _, c := range []struct {
		title string
		kind  state.Kind
	}{{"Overview", state.KindOverview}, {"Files", state.KindFiles}, {"Git", state.KindGit}} {
		f := start(t, wide, 60, onePane)
		f.offer(&listingArea{testArea: testArea{title: c.title}})
		f.model.openArea(c.kind)
		f.settle()
		f.sections("area:Turn the view", "area:Rename", "do:split_vertical", "do:split_horizontal", "do:new_tab",
			"do:new_agent", "do:full_width", "view:close")
		f.press("esc")
		f.opensTab(c.kind)
		f.sections("area:Turn the view", "area:Rename", "do:split_vertical", "do:split_horizontal", "do:new_tab",
			"do:new_agent", "do:rename_tab", "do:close_tab")
	}
}

func TestSettingIsFoundAndOpened(t *testing.T) {
	f, _ := startSettings(t, wide, 40, "format: 1\n")
	if ids := f.actions("tooltips"); len(ids) == 0 || !strings.HasPrefix(ids[0], "set:") {
		t.Fatalf("finds %q", ids)
	}
	if row := f.listed()[0]; !strings.Contains(row, "Setting · Appearance") {
		t.Errorf("row %q", row)
	}
	f.press("enter")
	p, ok := f.model.pop.(*settingsPage)
	if !ok || settingsSections[p.section].name != "Appearance" {
		t.Fatalf("open %T", f.model.pop)
	}
	if l := p.layout(f.model); p.controlRect(l, p.at).Width == 0 || l.items[p.at].label != "Tooltips" {
		t.Errorf("at %d", p.at)
	}
}

func TestTabsOfOtherSpacesAreFound(t *testing.T) {
	f := start(t, wide, 40, threeSpaces)
	ids := f.actions("tab")
	i := slices.IndexFunc(ids, func(id string) bool { return strings.HasPrefix(id, "tab:") })
	if i < 0 {
		t.Fatalf("no tab of another space: %q", ids)
	}
}
