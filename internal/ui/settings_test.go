package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// startSettings is a user interface with a settings file, which its client reads as the program does.
func startSettings(t *testing.T, width, height int, content string, lacks ...string) (*fixture, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	settings, _, err := config.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	side := &Sidebar{
		ConfigFile: path,
		Narrow:     func() int { return settings.Config().NarrowWidth },
		StatusLine: func() bool { return settings.Config().StatusLine },
		Panes:      func() config.PaneSettings { return settings.Config().Panes },
		Mouse:      func() config.Mouse { return settings.Config().Mouse },
		Tabs:       func() config.Tabs { return settings.Config().Tabs },
		Settings:   func() config.SidebarSettings { return settings.Config().Sidebar },

		RedrawOnFocus: func() bool { return settings.Config().RedrawOnFocus },
		Icons:         func() string { return settings.Config().Icons },
		Prompts:       &Prompts{Layout: func() string { return settings.Config().PromptLayout }},
		Alerts: &Alerts{Settings: func() config.Notify { return settings.Config().Notify },
			Reload: func() { settings.Reload() }},
	}
	return startSide(t, width, height, side, onePane, lacks...), path
}

func (f *fixture) wantFile(path, want string) {
	f.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	if string(data) != want {
		f.t.Errorf("the file is %q, want %q", data, want)
	}
}

func (f *fixture) page() *settingsPage {
	f.t.Helper()
	p, ok := f.model.pop.(*settingsPage)
	if !ok {
		f.t.Fatalf("the settings are not open, but %T", f.model.pop)
	}
	return p
}

// section clicks a section by its name.
func (f *fixture) section(name string) {
	f.t.Helper()
	for i, s := range settingsSections {
		if s.name == name {
			if p, ok := f.model.pop.(*settingsPage); ok && !f.model.narrow() {
				p.scrollNav(f.model, i) // a low window shows only a part of the sections
				f.send(wakeMsg{})
			}
			f.on("section:" + strconv.Itoa(i))
			f.settle()
			return
		}
	}
	f.t.Fatalf("no section %s", name)
}

const settingsFile = "# mine\nformat: 1\nnarrow_width: 50 # phone\n"

func TestSettingsOpenFromMenuAndKey(t *testing.T) {
	f, _ := startSettings(t, wide, 24, settingsFile)
	f.press("ctrl+b", "s")
	f.page()
	f.press("esc")
	f.on("menu")
	f.settle()
	f.choose("Settings")
	f.page()
	f.on("popupclose")
	if f.model.pop != nil {
		t.Error("the page did not close")
	}
}

func TestSettingsOpenFromTheSwitcher(t *testing.T) {
	f, _ := startSettings(t, 40, 24, settingsFile)
	f.line("do:settings")
	f.page()
	f.snapshot("settings_narrow")
	f.on("settingspick")
	f.settle()
	f.snapshot("settings_narrow_sections")
	f.section("Notifications")
	if f.page().picking || settingsSections[f.page().section].name != "Notifications" {
		t.Errorf("section %d, picking %t", f.page().section, f.page().picking)
	}
}

func TestSettingsClickAppliesAtOnce(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.press("ctrl+b", "s")
	f.section("Notifications")
	f.server.Requests()
	f.on("setting:0") // the list of how to tell
	f.on("choice:1")  // in crew
	f.settle()
	f.want("config.reload")
	f.wantFile(path, settingsFile+"notify_delivery: crew\n")
	if got := f.model.side.Alerts.Settings().Delivery; got != config.DeliveryCrew {
		t.Errorf("the client has %q", got)
	}
	f.on("choice:1") // chosen already
	f.want()
	f.press("esc")
	f.snapshot("settings_wide")
}

func TestSettingsTypedValue(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.press("ctrl+b", "s")
	f.on("setting:3") // after the theme, the terminal colors and the status line
	f.press("backspace", "backspace")
	f.typeText("9")
	f.press("enter") // too small
	if p := f.page(); p.editing == "" || !strings.Contains(p.note, "from 20 to 200") {
		t.Errorf("editing %q, note %q", p.editing, p.note)
	}
	f.wantFile(path, settingsFile)
	f.snapshot("settings_wrong")
	f.press("backspace")
	f.typeText("120")
	f.press("enter")
	f.wantFile(path, "# mine\nformat: 1\nnarrow_width: 120 # phone\n")
	if !f.model.narrow() {
		t.Error("the new width does not hold")
	}
	f.press("enter", "esc")
	if f.page().editing != "" {
		t.Error("esc did not end typing")
	}
}

func TestSettingsKeyboardReachesValues(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.press("ctrl+b", "s", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "tab") // Files
	f.press("enter", "down", "enter")
	f.wantFile(path, settingsFile+"file_editor: external\n")
	f.press("down", "enter")
	if f.page().editing != "worktree_directory" {
		t.Errorf("editing %q", f.page().editing)
	}
}

func TestSettingsChangedFileIsReadAgain(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.press("ctrl+b", "s")
	f.section("Updates")
	other := settingsFile + "agent_rules_update: false\n"
	if err := os.WriteFile(path, []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	f.on("setting:3") // off
	f.settle()
	f.wantFile(path, other)
	p := f.page()
	if !strings.Contains(p.note, "read again") || p.file.Value("agent_rules_update") != false {
		t.Errorf("note %q, value %v", p.note, p.file.Value("agent_rules_update"))
	}
}

func TestSettingsUpdates(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.press("ctrl+b", "s")
	f.section("Updates")
	f.on("setting:2") // automatic updates on
	f.settle()
	f.wantFile(path, settingsFile+"update_auto: true\n")
	f.snapshot("settings_updates")
}

func TestSettingsNameWhyAFileIsNotWritten(t *testing.T) {
	const content = "format: 9\n"
	f, path := startSettings(t, wide, 24, content)
	f.press("ctrl+b", "s", "enter")
	f.wantFile(path, content)
	f.snapshot("settings_blocked")
}

func TestSettingsScroll(t *testing.T) {
	f, _ := startSettings(t, wide, 8, settingsFile)
	f.press("ctrl+b", "s", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "tab") // Notifications
	x, y := f.find("scroll:0")
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: x, Y: y})
	if f.page().first != wheelRows {
		t.Errorf("first line %d", f.page().first)
	}
}

func TestSettingsSwitchImagesOff(t *testing.T) {
	f, path := startSettings(t, wide, 24, "format: 1\n")
	f.press("ctrl+b", "s")
	f.section("Terminal")
	p := f.page()
	l := p.layout(f.model)
	if len(l.controls) < 2 || !l.controls[1].on {
		t.Fatalf("controls %+v", l.controls)
	}
	p.run(f.model, 1)
	f.settle()
	f.wantFile(path, "format: 1\nterminal_images: false\n")
}

func TestSettingsSwitchRestartingProgramsOff(t *testing.T) {
	f, path := startSettings(t, wide, 24, "format: 1\n")
	f.press("ctrl+b", "s")
	f.section("Terminal")
	p := f.page()
	l := p.layout(f.model)
	if len(l.controls) < 4 || !l.controls[3].on {
		t.Fatalf("controls %+v", l.controls)
	}
	p.run(f.model, 3)
	f.settle()
	f.wantFile(path, "format: 1\nrestart_programs: false\n")
}

func TestSettingsSwitchSavingContentsOn(t *testing.T) {
	f, path := startSettings(t, wide, 24, "format: 1\n")
	f.press("ctrl+b", "s")
	f.section("Terminal")
	p := f.page()
	l := p.layout(f.model)
	if len(l.controls) < 3 || l.controls[2].on {
		t.Fatalf("controls %+v", l.controls)
	}
	p.run(f.model, 2)
	f.settle()
	f.wantFile(path, "format: 1\nsave_contents: true\n")
	f.sends(api.MethodConfigReload)
}
