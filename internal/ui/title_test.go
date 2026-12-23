package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func startTitle(t *testing.T, format *string, prepare func(*state.Session)) *fixture {
	t.Helper()
	f := startSide(t, wide, 24, &Sidebar{WindowTitle: func() string { return *format }}, prepare)
	f.model.hostname = "devbox"
	return f
}

func (f *fixture) wantTitle(want string) {
	f.t.Helper()
	if got := f.model.wantedTitle(); got != want {
		f.t.Errorf("title = %q, want %q", got, want)
	}
}

func TestWindowTitlePlaceholders(t *testing.T) {
	var format string
	f := startTitle(t, &format, func(s *state.Session) {
		onePane(s)
		sp := s.Spaces[0]
		sp.Name, sp.Tabs[0].Name = "api", "build"
		sp.Tabs[0].Pane(sp.Tabs[0].PaneIDs()[0]).Name = "logs"
	})
	f.server.Describe(api.Pane{ID: f.paneIDs()[0], Status: api.StatusRunning, Title: "⠋ compiling"})
	f.settle()
	for format2, want := range map[string]string{
		"":                        "",
		"{hostname}: {workspace}": "devbox: api",
		"{tab}|{pane}":            "build|logs",
		"[{terminal_title}]":      "[compiling]",
		"{nope}":                  "",
	} {
		format = format2
		f.wantTitle(want)
	}
}

func TestWindowTitleIsHarmlessText(t *testing.T) {
	format := "{workspace}"
	f := startTitle(t, &format, func(s *state.Session) {
		onePane(s)
		s.Spaces[0].Name = " a\x1b]2;b\x07\u009c\n" + strings.Repeat("x", 300)
	})
	f.wantTitle("a]2;b " + strings.Repeat("x", maxTitle-6))
}

func TestWindowTitleFollowsTheSpace(t *testing.T) {
	format := "{workspace}"
	f := startTitle(t, &format, func(s *state.Session) {
		onePane(s)
		onePane(s)
		s.Spaces[0].Name, s.Spaces[1].Name = "api", "web"
	})
	before := f.model.View().WindowTitle
	actions["next_workspace"](f.model)
	f.settle()
	if after := f.model.View().WindowTitle; before == after || before+after != "apiweb" && before+after != "webapi" {
		t.Errorf("the title went from %q to %q", before, after)
	}
}

func TestEmptyFormatGivesTheTitleBack(t *testing.T) {
	format := ""
	f := startTitle(t, &format, onePane)
	step := func(now, title string, raw ...string) {
		t.Helper()
		format = now
		f.model.dirty = true
		f.model.noteTitle()
		var got []string
		for _, cmd := range f.model.later {
			if msg, ok := cmd().(tea.RawMsg); ok {
				got = append(got, msg.Msg.(string))
			}
		}
		f.model.later = nil
		if set := f.model.View().WindowTitle; set != title || !slices.Equal(got, raw) {
			t.Errorf("format %q: title %q and %q, want %q and %q", now, set, got, title, raw)
		}
	}
	step("", "")
	step("a", "a")
	step("", "a", restoreTitle+saveTitle) // the same title in the view, so the renderer sends none
	step("", "a")
	step("a", "a", ansi.SetWindowTitle("a"))
	step("", "a", restoreTitle+saveTitle)
	step("b", "b")
}

func TestWithoutActivity(t *testing.T) {
	for title, want := range map[string]string{
		"  ⠙   task  ": "task", "✳ task": "task", "⠋ ⠙ task": "⠙ task", "⠋": "", "": "",
		"★ production": "★ production", "✳task": "✳task", "task ⠋ detail": "task ⠋ detail",
	} {
		if got := withoutActivity(title); got != want {
			t.Errorf("%q gives %q, want %q", title, got, want)
		}
	}
}
