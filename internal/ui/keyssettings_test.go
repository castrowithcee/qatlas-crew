package ui

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

const keysContent = "# mine\nformat: 1\nkeys: # own\n  zoom: prefix+z # quick\ncommands:\n  - key: ctrl+alt+m\n    command: make\n"

// startKeys opens the section Keys over a file, which the keys of the client follow.
func startKeys(t *testing.T, width, height int, content string) (*fixture, string) {
	t.Helper()
	f, path := startSettings(t, width, height, content)
	f.model.side.Prompts.Keys = func() *config.Keymap { return config.ReadFile(path).Config.Keymap() }
	f.model.openSettingsAt(slices.IndexFunc(settingsSections, func(s settingsSection) bool { return s.name == sectionKeys }))
	f.settle()
	return f, path
}

// keyControl is the number of the control with label of the row with the name row.
func (f *fixture) keyControl(row, label string) int {
	f.t.Helper()
	n := 0
	for _, it := range f.page().layout(f.model).items {
		if it.label == row {
			for i, c := range it.controls {
				if c.label == label {
					return n + i
				}
			}
		}
		n += len(it.controls)
	}
	f.t.Fatalf("no control %q of %q", label, row)
	return 0
}

// clickKey clicks a control of a row, scrolled into view first.
func (f *fixture) clickKey(row, label string) {
	f.t.Helper()
	i := f.keyControl(row, label)
	f.page().focus(f.model, i)
	f.settle()
	f.on("setting:" + strconv.Itoa(i))
	f.settle()
}

func (f *fixture) question() *dialog {
	f.t.Helper()
	d, ok := f.model.pop.(*dialog)
	if !ok {
		f.t.Fatalf("no question, but %T", f.model.pop)
	}
	return d
}

// pressKey sends a key with modifiers that keys cannot name.
func (f *fixture) pressKey(k tea.Key) {
	f.t.Helper()
	f.send(tea.KeyPressMsg(k), tea.KeyReleaseMsg(k))
	f.settle()
}

func (f *fixture) wantContent(path string, has ...string) {
	f.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, want := range has {
		if !strings.Contains(string(data), want) {
			f.t.Errorf("the file is %q, without %q", data, want)
		}
	}
}

func TestKeysRecordAndRemove(t *testing.T) {
	f, path := startKeys(t, wide, 30, keysContent)
	f.clickKey("New tab", "Add key")
	f.press("enter") // after the prefix is chosen first
	f.press("enter") // the key that is recorded
	if d := f.question(); !strings.Contains(strings.Join(d.lines, " "), "prefix+enter") {
		t.Fatalf("lines %q", d.lines)
	}
	f.press("enter")
	f.wantContent(path, "# mine", "zoom: prefix+z # quick", "new_tab: prefix+enter")
	if _, bound := f.model.keymap().Prefixed("enter"); !bound {
		t.Error("the client does not have the key")
	}
	f.clickKey("New tab", "prefix+enter ×")
	f.wantFile(path, keysContent)

	// Every key is recorded, those that open the list of actions too.
	for _, name := range []string{"ctrl+b", "tab", "ctrl+space"} {
		f.clickKey("New tab", "Add key")
		f.on("choice:1") // on its own
		f.settle()
		switch name {
		case "ctrl+space":
			f.pressKey(tea.Key{Code: tea.KeySpace, Mod: tea.ModCtrl})
		default:
			f.press(name)
		}
		if got := strings.Join(f.question().lines, " "); !strings.Contains(got, name) {
			t.Errorf("%s was not recorded: %q", name, got)
		}
		f.press("esc")
	}
	f.wantFile(path, keysContent)

	// A held key is no second one, and a release none at all.
	f.clickKey("New tab", "Add key")
	f.press("enter")
	held := key("x")
	held.IsRepeat = true
	f.send(tea.KeyPressMsg(held), tea.KeyReleaseMsg(held))
	f.settle()
	if f.page0() == nil {
		t.Fatal("a repeat was recorded")
	}
	f.press("esc")
	f.page() // esc cancels the recording and closes nothing else
}

// page0 is the settings that a recording waits over, nil if none does.
func (f *fixture) page0() *settingsPage {
	if d, ok := f.model.pop.(*dialog); ok {
		if p, ok := d.under.(*settingsPage); ok && p.keys.capture != nil {
			return p
		}
	}
	return nil
}

func TestKeysConflictAsksAndCancelsByDefault(t *testing.T) {
	f, path := startKeys(t, wide, 30, keysContent)
	record := func(row string, k string) {
		f.clickKey(row, "Add key")
		f.press("enter")
		f.press(k)
	}
	record("New tab", "z")
	if got := strings.Join(f.question().lines, " "); !strings.Contains(got, "Used by Zoom the group. Move it here?") {
		t.Fatalf("lines %q", got)
	}
	f.press("enter") // Cancel is chosen
	f.wantFile(path, keysContent)
	record("New tab", "z")
	f.on("choice:0")
	f.settle()
	f.wantContent(path, "# mine", "new_tab: prefix+z")
	if strings.Contains(read(t, path), "zoom") {
		t.Error("zoom kept its key")
	}

	f.clickKey("New tab", "Add key") // a command cannot give up its key
	f.on("choice:1")
	f.settle()
	f.pressKey(tea.Key{Code: 'm', Mod: tea.ModCtrl | tea.ModAlt})
	if d := f.question(); !strings.Contains(strings.Join(d.lines, " "), "Change it in config.yaml.") ||
		slices.Contains(d.buttons, "Move here") {
		t.Errorf("%q %q", d.lines, d.buttons)
	}
	f.press("esc")

	f.clickKey("New tab", "Add key") // a plain key alone is refused
	f.on("choice:1")
	f.settle()
	f.press("x")
	if d := f.question(); slices.Contains(d.buttons, "Use this key") ||
		!strings.Contains(strings.Join(d.lines, " "), "would take a key from the programs") {
		t.Errorf("%q %q", d.lines, d.buttons)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestKeysResetAndSearch(t *testing.T) {
	f, path := startKeys(t, wide, 30, keysContent)
	f.clickKey("Zoom the group", "Reset")
	f.wantContent(path, "# mine", "keys: # own")
	if strings.Contains(read(t, path), "zoom") {
		t.Error("zoom was not reset")
	}

	f.clickKey("Prompt editor", "ctrl+g ×")
	f.wantContent(path, `prompt_key: ""`)
	f.clickKey("Prompt editor", "Reset")
	f.wantContent(path, "# mine")

	// By keyboard: into the search of the section, then by a pressed key.
	f.clickKey("Find", "Search")
	f.typeText("zoom")
	if items := f.page().layout(f.model).items; items[len(items)-1].label != "Zoom the group" {
		t.Errorf("found %q", items[len(items)-1].label)
	}
	f.press("esc")
	f.clickKey("", "Press a key")
	f.pressKey(tea.Key{Code: 'b', Mod: tea.ModCtrl})
	if items := f.page().layout(f.model).items; items[len(items)-1].label != "Prefix" {
		t.Errorf("found %q", items[len(items)-1].label)
	}
	f.press("esc") // clears the search first
	if f.page().keys.filtered() {
		t.Error("esc did not clear the search")
	}

	before := read(t, path)
	f.clickKey("", "Reset all")
	f.press("enter") // Cancel is chosen
	f.wantFile(path, before)
	f.clickKey("New tab", "Add key")
	f.press("enter")
	f.press("t")
	f.press("enter")
	before = read(t, path)
	f.clickKey("", "Reset all")
	f.on("choice:0")
	f.settle()
	note := f.page().note
	_, backup, found := strings.Cut(note, "The file from before is ")
	if !found || read(t, backup) != before {
		t.Errorf("note %q", note)
	}
	f.wantContent(path, "# mine", "commands:", "command: make")
	if strings.Contains(read(t, path), "new_tab") {
		t.Error("not all keys were reset")
	}
}

func TestKeysOfAChangedFile(t *testing.T) {
	f, path := startKeys(t, wide, 30, keysContent)
	other := keysContent + "theme: nord\n"
	if err := os.WriteFile(path, []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	f.clickKey("Zoom the group", "prefix+z ×")
	f.wantFile(path, other)
	if note := f.page().note; !strings.Contains(note, "changed meanwhile") {
		t.Errorf("note %q", note)
	}
}

func TestKeysSection(t *testing.T) {
	f, _ := startKeys(t, wide, 30, keysContent)
	if !slices.ContainsFunc(f.model.settingCommands(), func(c command) bool { return c.name == sectionKeys }) {
		t.Error("the list of actions does not find the section")
	}
	f.snapshot("settings_keys")
	f, _ = startKeys(t, 40, 24, keysContent)
	f.snapshot("settings_keys_narrow")
}
