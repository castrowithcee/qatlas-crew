package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/doctor"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// leftBehindIn are a process of the pane and a known service there, started a fixed time ago.
func leftBehindIn(f *fixture, pane state.ID) []api.Leftover {
	ago := func(d time.Duration) int64 { return f.model.now().Add(-d).UnixMilli() }
	return []api.Leftover{
		{ID: "11-1", Pane: pane, PID: 11, Name: "node", StartedMS: ago(2*time.Hour + 5*time.Minute + 30*time.Second),
			CPUMS: 63_000, Memory: 120 << 20},
		{ID: "12-1", Pane: pane, PID: 12, Name: "tmux", StartedMS: ago(73 * time.Hour), Service: "tmux", Memory: 3 << 20},
	}
}

func TestClosingWithDetachedProcesses(t *testing.T) {
	for _, c := range []struct {
		name    string
		ends    string
		older   bool
		buttons []string
		press   int
		want    []string // of the requests that end or close
	}{
		{name: "end all", buttons: []string{"End all and close", "Close, keep running", "Cancel"},
			want: []string{`leftover.end {"all":true,"panes":[%q]}`, `tab.close {"id":%q}`}},
		{name: "keep running", press: 1, buttons: []string{"End all and close", "Close, keep running", "Cancel"},
			want: []string{`tab.close {"id":%q}`}},
		{name: "cancel", press: 2, buttons: []string{"End all and close", "Close, keep running", "Cancel"}},
		{name: "windows", ends: api.EndsAll, buttons: []string{"Close", "Cancel"}, want: []string{`tab.close {"id":%q}`}},
		{name: "older server", older: true, buttons: []string{"End all and close", "Close, keep running", "Cancel"}},
		{name: "ended by the setting", ends: api.EndsOthers, want: []string{`tab.close {"id":%q}`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := startClose(t, config.ConfirmRunning, api.CloseCheck{}, "")
			tab := f.tabIDs()[1]
			_, one := f.model.tab(tab)
			pane := one.Pane.ID
			f.server.Answer(api.MethodCloseCheck, func(json.RawMessage) (any, string) {
				found := api.CloseCheck{Detached: leftBehindIn(f, pane), EndsDetached: c.ends}
				if c.older {
					found.Detached[0].ID, found.Detached[1].ID = "", ""
				}
				return found, ""
			})
			f.server.Answer(api.MethodLeftoverEnd, func(json.RawMessage) (any, string) { return api.LeftoverEnded{}, "" })
			f.model.closeTabID(tab)
			f.settle()
			d, asked := f.model.pop.(*dialog)
			if asked != (c.buttons != nil) || asked && !slices.Equal(d.buttons, c.buttons) {
				t.Fatalf("question %v: %+v", asked, f.model.pop)
			}
			if asked {
				d.press(f.model, c.press)
				f.settle()
			}
			wantRequests(t, f, c.want, tab, pane)
			if d, ok := f.model.pop.(*dialog); c.older != (ok && d.title == outdatedTitle) {
				t.Errorf("after an older server %+v", f.model.pop)
			}
		})
	}
}

// wantRequests compares the requests that end or close. want has a verb for the id of the tab or the pane.
func wantRequests(t *testing.T, f *fixture, want []string, tab, pane state.ID) {
	t.Helper()
	var got, filled []string
	for _, r := range f.requests() {
		if strings.HasPrefix(r, "leftover.end ") || strings.HasPrefix(r, "tab.close ") {
			got = append(got, r)
		}
	}
	for _, one := range want {
		id := tab
		if strings.HasPrefix(one, "leftover") {
			id = pane
		}
		filled = append(filled, fmt.Sprintf(one, id))
	}
	if !slices.Equal(got, filled) {
		t.Errorf("got %q, want %q", got, filled)
	}
}

func TestCloseQuestionNamesDetachedProcesses(t *testing.T) {
	for name, size := range map[string][2]int{"leftovers_close": {wide, 24}, "leftovers_close_narrow": {40, 24}} {
		f := startSide(t, size[0], size[1], &Sidebar{Narrow: func() int { return 50 }}, threeTabs)
		tab := f.tabIDs()[1]
		f.server.Answer(api.MethodCloseCheck, func(json.RawMessage) (any, string) {
			return api.CloseCheck{Programs: []string{"claude"}, Detached: leftBehindIn(f, "w1:p2")}, ""
		})
		f.model.closeTabID(tab)
		f.settle()
		f.snapshot(name)
	}
}

// listing answers the list with what is left, which ending takes from it.
func listing(f *fixture) *[]api.Leftover {
	list := leftBehindIn(f, f.paneIDs()[0])
	list = append(list, api.Leftover{ID: "13-1", Pane: "w9:p9", Closed: true, PID: 13, Name: "python3 \x1b[31mx",
		Memory: 1 << 30})
	f.server.Answer(api.MethodLeftoverList, func(json.RawMessage) (any, string) {
		return api.Leftovers{Processes: list}, ""
	})
	f.server.Answer(api.MethodLeftoverEnd, func(raw json.RawMessage) (any, string) {
		var p api.LeftoverEnd
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, "invalid"
		}
		list = slices.DeleteFunc(list, func(l api.Leftover) bool {
			return p.All && l.Service == "" || slices.Contains(p.IDs, l.ID)
		})
		return api.LeftoverEnded{}, ""
	})
	return &list
}

func TestLeftoverListEnds(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	list := listing(f)
	f.model.showLeftovers()
	f.settle()
	f.snapshot("leftovers_list")
	f.press("delete")
	f.settle()
	if len(*list) != 2 || (*list)[0].Name != "tmux" {
		t.Fatalf("after End: %+v", *list)
	}
	f.press("ctrl+e")
	f.settle()
	if len(*list) != 1 || (*list)[0].Name != "tmux" {
		t.Fatalf("after End all: %+v", *list)
	}
}

func TestLeftoverListNarrowAndOlder(t *testing.T) {
	f := startSide(t, 40, 30, &Sidebar{Narrow: func() int { return 50 }}, threeTabs)
	listing(f)
	f.model.showLeftovers()
	f.settle()
	f.snapshot("leftovers_list_narrow")

	f.model.closePopup()
	f.server.Answer(api.MethodLeftoverList, func(json.RawMessage) (any, string) {
		return api.Leftovers{Processes: []api.Leftover{{Pane: "w1:p1", PID: 11, Name: "node"}}}, ""
	})
	f.model.showLeftovers()
	f.settle()
	f.press("ctrl+e")
	f.settle()
	if d, ok := f.model.pop.(*dialog); !ok || d.title != outdatedTitle {
		t.Errorf("no word about the older server: %+v", f.model.pop)
	}
	if slices.ContainsFunc(f.requests(), func(r string) bool { return strings.HasPrefix(r, "leftover.end") }) {
		t.Error("an older server was asked to end")
	}
}

func TestLeftBehindIsToldOnceAndLeadsToTheList(t *testing.T) {
	f := start(t, wide, 24, threeTabs)
	listing(f)
	f.server.Change(func(s *state.Session) { s.NoteLeftovers("w9:p9") })
	f.settle()
	toast, ok := f.model.alerts.toasts.Shown()
	if !ok || toast.Title != "Processes left behind" {
		t.Fatalf("toast %v %+v", ok, toast)
	}
	f.snapshot("leftovers_toast")
	f.model.openToast()
	f.settle()
	if _, ok := f.model.alerts.toasts.Shown(); ok {
		t.Error("told twice")
	}
	if list, ok := f.model.pop.(*searchList); !ok || list.title != leftoversTitle {
		t.Fatalf("got %+v", f.model.pop)
	}
}

func TestDoctorOffersTheListForThisSession(t *testing.T) {
	f := start(t, wide, 24, threeTabs)
	report := func(id string, s kit.Severity) kit.Report {
		return kit.Report{Findings: []kit.Finding{{ID: id, Severity: s}}}
	}
	f.model.side.Sessions = &Sessions{Current: "nightly"}
	for _, c := range []struct {
		report kit.Report
		want   bool
	}{
		{report(doctor.LeftoversID("nightly"), kit.SeverityWarning), true},
		{report(doctor.LeftoversID("nightly"), kit.SeverityOK), false},
		{report(doctor.LeftoversID("other"), kit.SeverityWarning), false},
	} {
		if got := f.model.listsLeftovers(c.report); got != c.want {
			t.Errorf("%+v: %v", c.report.Findings, got)
		}
	}
}
