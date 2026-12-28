package ui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// list is the open list of the settings.
func (f *fixture) list() settingsList {
	f.t.Helper()
	return f.page().layout(f.model).list
}

func (f *fixture) wantTheme(path, name string) {
	f.t.Helper()
	f.wantFile(path, settingsFile+"theme: "+name+"\n")
}

func TestSettingsListStaysWhileValuesAreTried(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.press("ctrl+b", "s")
	f.on("setting:0")
	themes := config.Themes()
	f.on("choice:2")
	f.wantTheme(path, themes[2])
	f.on("choice:3")
	f.wantTheme(path, themes[3])
	f.press("down")
	f.wantTheme(path, themes[4])
	f.press("up", "up")
	f.wantTheme(path, themes[2])
	if !f.list().open() {
		t.Fatal("the list closed")
	}
	f.snapshot("settings_list")
	f.send(tea.KeyPressMsg{Code: tea.KeyEnd})
	f.settle()
	f.wantTheme(path, themes[len(themes)-1])
	f.press("esc")
	if f.list().open() {
		t.Error("esc did not close the list")
	}
	f.wantTheme(path, themes[len(themes)-1])
	f.press("enter", "enter")
	if f.list().open() {
		t.Error("enter did not close the list")
	}
	f.press("esc")
	if f.model.pop != nil {
		t.Error("esc did not close the settings")
	}
}

// Fast changes leave the last value, as every one is written before the next is taken.
func TestSettingsListKeepsTheLastOfFastChanges(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.press("ctrl+b", "s", "enter")
	f.send(keys("down", "down", "down", "down", "up")...)
	f.settle()
	f.wantTheme(path, config.Themes()[3])
}

func TestSettingsClickBesideClosesOnlyTheList(t *testing.T) {
	f, _ := startSettings(t, wide, 24, settingsFile)
	f.press("ctrl+b", "s")
	box := func() Rect { return f.page().layout(f.model).box }()
	for _, at := range [][2]int{{box.X + 2, box.Y + 5}, {0, 0}, {box.X + box.Width - 3, box.Y}} {
		f.on("setting:0")
		f.tap(at[0], at[1])
		f.settle()
		if p := f.page(); p.list != "" || p.section != 0 {
			t.Errorf("click at %v: list %q, section %d", at, p.list, p.section)
		}
	}
}

func TestSettingsListScrollsAndStaysOnTheScreen(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.press("ctrl+b", "s", "enter")
	for _, size := range [][2]int{{wide, 24}, {40, 24}, {40, 10}, {20, 5}, {wide, 24}} {
		f.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		f.settle()
		s := f.list()
		if !s.open() {
			t.Fatalf("%v: the list closed", size)
		}
		if s.box.X < 0 || s.box.Y < 0 || s.box.X+s.box.Width > size[0] || s.box.Y+s.box.Height > size[1] {
			t.Errorf("%v: the list is at %+v", size, s.box)
		}
		if first := f.page().listFirst; s.now < first || s.now >= first+s.rows.Height {
			t.Errorf("%v: the value %d does not show from %d", size, s.now, first)
		}
	}
	x, y := f.find("choice:0")
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: x, Y: y})
	if f.page().listFirst != wheelRows {
		t.Errorf("first choice %d", f.page().listFirst)
	}
	f.find("scroll:0")
	f.on("choice:0")
	f.settle()
	f.wantTheme(path, config.Themes()[wheelRows])
}

func TestSettingsListInTheNarrowView(t *testing.T) {
	f, _ := startSettings(t, 40, 24, settingsFile)
	f.line("do:settings")
	f.on("setting:0")
	f.snapshot("settings_narrow_list")
}

func TestSettingsListDoesNotOverwriteAChangedFile(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.press("ctrl+b", "s", "enter")
	other := settingsFile + "theme: nord\n"
	if err := os.WriteFile(path, []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	f.press("down")
	f.wantFile(path, other)
	p := f.page()
	if s := f.list(); !strings.Contains(p.note, "read again") || s.choices[s.now].label != "nord" {
		t.Errorf("note %q, choice %d", p.note, s.now)
	}
}
