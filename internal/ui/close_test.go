package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// startClose is a user interface with the given setting, whose server answers
// what runs with found, or fails with code.
func startClose(t *testing.T, when string, found api.CloseCheck, code string) *fixture {
	t.Helper()
	side := &Sidebar{Narrow: func() int { return 0 }, Tabs: func() config.Tabs {
		t := config.DefaultTabs()
		t.ConfirmClose = when
		return t
	}}
	f := startSide(t, wide, 24, side, threeTabs)
	f.server.Answer(api.MethodCloseCheck, func(json.RawMessage) (any, string) { return found, code })
	return f
}

func TestClosingAsksByWhatRuns(t *testing.T) {
	running := api.CloseCheck{Programs: []string{"claude"}}
	const unknown = "It cannot be told whether a program still runs."
	for _, c := range []struct {
		name, when string
		found      api.CloseCheck
		code       string
		lines      []string // of the question, nil to close at once
	}{
		{name: "waiting shell", when: config.ConfirmRunning},
		{name: "agent", when: config.ConfirmRunning, found: running, lines: []string{"Still running: claude"}},
		{name: "unknown", when: config.ConfirmRunning, found: api.CloseCheck{Unknown: true}, lines: []string{unknown}},
		{name: "older server", when: config.ConfirmRunning, code: api.CodeUnknownMethod, lines: []string{unknown}},
		{name: "always", when: config.ConfirmAlways, lines: []string{"This tab and its programs will end."}},
		{name: "never", when: config.ConfirmNever, found: running},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := startClose(t, c.when, c.found, c.code)
			id := f.tabIDs()[1]
			f.model.closeTabID(id)
			f.settle()
			closed := fmt.Sprintf(`tab.close {"id":%q}`, id)
			d, asked := f.model.pop.(*dialog)
			if asked != (c.lines != nil) || asked && !slices.Equal(d.lines, c.lines) {
				t.Fatalf("question %v: %+v", asked, f.model.pop)
			}
			if asked {
				f.press("enter")
			}
			if got := f.requests(); got[len(got)-1] != closed {
				t.Errorf("got %q", got)
			}
		})
	}
}
