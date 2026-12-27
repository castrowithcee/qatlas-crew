package ui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func withMouse(f *fixture, change func(*config.Mouse)) {
	set := config.DefaultMouse()
	change(&set)
	f.model.side.Mouse = func() config.Mouse { return set }
	f.model.relayout()
}

func TestWithoutCopyOnSelectCtrlCCopies(t *testing.T) {
	f, ids := shown(t, nil)
	withMouse(f, func(m *config.Mouse) { m.CopyOnSelect = false })
	f.server.Selected("see https")
	dragged := func() {
		f.send(press(1, 1), move(5, 1), release(5, 1))
		f.want(begin(ids[0], 0, 0), extend(ids[0], 4, 0), extend(ids[0], 4, 0),
			target2(api.MethodPaneSelection, ids[0]))
	}
	dragged()
	f.wantCopies()
	f.press("ctrl+c")
	f.want(target2(api.MethodPaneSelection, ids[0]), target2(api.MethodPaneSelectClear, ids[0]))
	f.wantCopies("see https")
	f.press("ctrl+c")
	if got := f.requests(); len(got) != 0 && !strings.HasPrefix(got[0], api.MethodPaneKey) {
		t.Errorf("the next ctrl+c is for the program: %v", got)
	}
	dragged()
	f.press("a")
	if got := strings.Join(f.requests(), "\n"); !strings.Contains(got, api.MethodPaneSelectClear) ||
		!strings.Contains(got, api.MethodPaneKey) {
		t.Errorf("another key drops the selection and goes on: %s", got)
	}
	f.wantCopies()
}

func TestWithoutMouseCapture(t *testing.T) {
	f, ids := shown(t, nil)
	if got := f.model.View().MouseMode; got != tea.MouseModeAllMotion {
		t.Errorf("by default %v", got)
	}
	withMouse(f, func(m *config.Mouse) { m.Capture = false })
	if got := f.model.View().MouseMode; got != tea.MouseModeNone {
		t.Errorf("without capture %v", got)
	}
	if strings.Contains(f.model.View().Content, newSpaceLabel) {
		t.Error("the button for a new space shows")
	}
	for _, it := range f.model.bar(f.model.layout().groups[0]) {
		if it.target.kind == onNewTab || it.target.kind == onSplitButton || it.id == "menu" {
			t.Errorf("the tab row has %s", it.id)
		}
	}
	f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: left + 1, Y: 2},
		tea.MouseReleaseMsg{Button: tea.MouseRight, X: left + 1, Y: 2})
	f.settle()
	if f.model.pop != nil {
		t.Error("the menu of the pane opened")
	}
	focused := f.client.Focused()
	for _, id := range ids {
		s := proto.Screen{}
		if screen := f.client.Screen(id); screen != nil {
			s = *screen
		}
		s.Mouse, s.Revision = proto.MouseButtons, s.Revision+1
		f.server.Show(id, s)
	}
	testutil.WaitFor(t, deadline, "the screen", func() bool {
		f.settle()
		return f.client.Screen(focused).Mouse != proto.MouseOff
	})
	if got := f.model.View().MouseMode; got != tea.MouseModeAllMotion {
		t.Errorf("a program that wants the mouse: %v", got)
	}
	f.server.Requests()
	f.send(press(1, 1), release(1, 1))
	if got := strings.Join(f.requests(), "\n"); !strings.Contains(got, api.MethodPaneMouse) {
		t.Errorf("the program gets the click: %s", got)
	}
}

func TestRightClickPassthroughModifier(t *testing.T) {
	f, ids := shown(t, func(s *proto.Screen) { s.Mouse = proto.MouseButtons })
	click := func(mod tea.KeyMod) []string {
		f.send(tea.MouseClickMsg{Button: tea.MouseRight, Mod: mod, X: left + 1, Y: 3},
			tea.MouseReleaseMsg{Button: tea.MouseRight, Mod: mod, X: left + 1, Y: 3})
		return f.requests()
	}
	for _, r := range click(tea.ModAlt) {
		if strings.HasPrefix(r, api.MethodPaneMouse) {
			t.Errorf("by default nothing passes: %s", r)
		}
	}
	f.press("esc")
	f.server.Requests()
	withMouse(f, func(m *config.Mouse) { m.RightClickModifier = "alt" })
	got := strings.Join(click(tea.ModAlt), "\n")
	if strings.Count(got, api.MethodPaneMouse) != 2 || strings.Contains(got, `"mods"`) || f.model.pop != nil {
		t.Errorf("the program gets press and release without the key, %s: %s", ids[0], got)
	}
}

func TestMouseSettingsHoldAfterReload(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	if got := f.model.View().MouseMode; got != tea.MouseModeAllMotion {
		t.Fatalf("by default %v", got)
	}
	if err := os.WriteFile(path, []byte(settingsFile+"mouse_capture: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.model.reloadConfig()
	f.settle()
	if got := f.model.View().MouseMode; got != tea.MouseModeNone {
		t.Errorf("after the reload %v", got)
	}
}
