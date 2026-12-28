package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// testWindows open a window of every kind.
var testWindows = map[string]struct {
	open func(m *Model)
	main string // the button of the main action, "" for none
	back bool   // esc leads to another window
}{
	"question": {main: "Close", open: func(m *Model) { m.askCloseSpace(m.space().ID) }},
	"risk": {main: "Discard", open: func(m *Model) {
		m.show(&dialog{title: "Discard changes?", lines: []string{"They will be lost."},
			buttons: []string{"Keep editing", "Discard"}, picks: []func(*Model){nil, func(*Model) {}}})
	}},
	"input": {main: "Save", open: func(m *Model) { m.renameSpace(m.space().ID) }},
	"text": {open: func(m *Model) {
		m.show(&dialog{title: "Qatlas Crew 1.1.0", aside: "this is your version", width: newsWidth, lines: []string{"· Pictures"}})
	}},
	"list":     {main: "Insert", open: func(m *Model) { m.showSnippets(m.client.Focused()) }},
	"goto":     {open: (*Model).showGoTo},
	"settings": {open: (*Model).openSettings},
	"values": {main: "Insert", back: true, open: func(m *Model) {
		b := m.readSnippets(m.client.Focused())
		e, _ := b.find(snippetID + ownSource + "/follow-log")
		m.useSnippet(b, e, false)
	}},
	"snippet": {main: "Save", back: true, open: func(m *Model) {
		m.editSnippet(m.readSnippets(m.client.Focused()), nil)
	}},
	"snippet_refused": {main: "Save", back: true, open: func(m *Model) {
		m.editSnippet(m.readSnippets(m.client.Focused()), nil)
		m.pop.(*snippetForm).save(m)
	}},
	"worktree": {main: "Create", open: func(m *Model) {
		m.show(&createForm{at: api.GitAt{Space: m.space().ID}, focus: focusBranch, name: field("topic"), path: field("/work/topic")})
	}},
	"worktrees": {open: func(m *Model) {
		m.show(&treeList{at: api.GitAt{Space: m.space().ID}, trees: []api.GitWorktree{{Path: "/work/topic", Branch: "topic"}}})
	}},
	"folder": {open: func(m *Model) {
		m.picker = &picker{machine: m.machine.now.ID, dirs: api.Dirs{Path: "/work", Dirs: []api.Dir{{Name: "api", Path: "/work/api"}}}}
		m.relayout()
	}},
}

func startWindows(t *testing.T, width int, ground string) *fixture {
	t.Helper()
	dir := t.TempDir()
	side := &Sidebar{ConfigFile: filepath.Join(dir, "config.yaml"), SnippetsDir: filepath.Join(dir, "snippets"),
		Theme: func() string { return "auto" }}
	for path, text := range map[string]string{side.ConfigFile: settingsFile, side.SnippetsDir + ".yaml": someSnippets} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f := startSide(t, width, 24, side, onePane)
	t.Cleanup(func() { look.Use(look.Resolve("terminal", tui.ProfileANSI16, appearance.State{})) })
	f.model.colors.profile = tui.ProfileTrueColor
	f.send(tea.BackgroundColorMsg{Color: map[string]color.Color{"dark": color.Black, "light": color.White}[ground]}, wakeMsg{})
	return f
}

func (f *fixture) window() windowLayout {
	f.t.Helper()
	switch w := f.model.pop.(type) {
	case *dialog:
		return w.layout(f.model).windowLayout
	case *searchList:
		return w.layout(f.model).windowLayout
	case *settingsPage:
		return w.layout(f.model).windowLayout
	case *snippetFill:
		return w.layout(f.model).windowLayout
	case *snippetForm:
		return w.layout(f.model).windowLayout
	case *createForm:
		return w.layout(f.model).windowLayout
	case *treeList:
		l, _, _ := w.layout(f.model)
		return l
	}
	if f.model.picker == nil {
		f.t.Fatal("no window")
	}
	return f.model.pickerLayout().windowLayout
}

// The layout does not depend on the colors, so each width has a ground of its own.
func TestWindowScreens(t *testing.T) {
	for name, w := range testWindows {
		for look, width := range map[string]int{"wide_dark": wide, "narrow_light": 40} {
			f := startWindows(t, width, look[strings.Index(look, "_")+1:])
			w.open(f.model)
			f.snapshot("window_" + name + "_" + look)
		}
	}
}

func TestWindowsConfirmAtTheLowerRight(t *testing.T) {
	keyNames := regexp.MustCompile(`\b(esc|enter|tab|ctrl|alt|shift|f\d+)\b`)
	for name, w := range testWindows {
		for _, width := range []int{wide, 40} {
			f := startWindows(t, width, "dark")
			w.open(f.model)
			l := f.window()
			for _, b := range append(l.manage, l.buttons...) {
				if keyNames.MatchString(b.label) {
					t.Errorf("%s at %d: the button %q names a key", name, width, b.label)
				}
				if b.main != (b.label == w.main) {
					t.Errorf("%s at %d: button %q, main %t", name, width, b.label, b.main)
				}
			}
			if len(l.buttons) == 0 {
				continue
			}
			order := footOrder(l.buttons)
			first, last := order[0], order[len(order)-1]
			bottom := l.box.Y + l.box.Height - 1
			if l.border {
				bottom--
			}
			at := l.buttonsAt[last]
			if !l.buttons[last].main || at.X+at.Width != l.content.X+l.content.Width || at.Y != bottom {
				t.Errorf("%s at %d: %q is at %v in %v", name, width, l.buttons[last].label, at, l.box)
			}
			if _, list := f.model.pop.(*searchList); !list && (!l.buttons[first].cancel || l.buttonsAt[first].X >= at.X) {
				t.Errorf("%s at %d: %q is first", name, width, l.buttons[first].label)
			}
		}
	}
}

func TestWindowsClose(t *testing.T) {
	ways := map[string]func(f *fixture){
		"×":      func(f *fixture) { f.on("popupclose") },
		"beside": func(f *fixture) { f.tap(0, 23) },
		"esc":    func(f *fixture) { f.press("esc") },
	}
	for name, w := range testWindows {
		for way, leave := range ways {
			for _, width := range []int{wide, 40} {
				if way == "beside" && width == 40 {
					continue // some take the whole screen there
				}
				f := startWindows(t, width, "dark")
				w.open(f.model)
				before, picker := f.model.pop, f.model.picker != nil
				if way == "×" && picker {
					f.on("pickclose")
				} else {
					leave(f)
				}
				if f.model.picker != nil || before != nil && f.model.pop == before || f.model.pop != nil && !w.back {
					t.Errorf("%s at %d does not close with %s", name, width, way)
				}
			}
		}
	}
}

func TestEnterClosesWhatOnlyShows(t *testing.T) {
	f := startWindows(t, wide, "dark")
	f.model.inform("Worktree removed", "It is gone.")
	if l := f.window(); len(l.buttons) > 0 {
		t.Errorf("buttons %v", l.buttons)
	}
	f.press("enter")
	f.asks("")
}

// The cautious choice keeps the keyboard, wherever it stands.
func TestKeysFollowTheButtonsOfADialog(t *testing.T) {
	f := startWindows(t, wide, "dark")
	did := ""
	pick := func(name string) func(*Model) { return func(*Model) { did = name } }
	ask := func(keys ...string) string {
		did = "nothing"
		f.model.show(&dialog{title: "Unsaved changes", buttons: []string{"Cancel", "Save", "Discard"},
			picks: []func(*Model){nil, pick("save"), pick("discard")}})
		f.press(append(keys, "enter")...)
		f.settle()
		f.asks("")
		return did
	}
	for keys, want := range map[string]string{"": "nothing", "tab": "discard", "right right": "save", "left": "save", "shift+tab": "save"} {
		if got := ask(strings.Fields(keys)...); got != want {
			t.Errorf("%q does %s, want %s", keys, got, want)
		}
	}
}
