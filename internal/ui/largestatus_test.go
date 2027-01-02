package ui

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// largeStatus starts a user interface whose folder is a repository with files and functions over their limits.
func largeStatus(t *testing.T, width int, answer api.OverviewLarge, lacks ...string) *fixture {
	t.Helper()
	f := startSide(t, width, 10, &Sidebar{Narrow: func() int { return 0 }},
		func(s *state.Session) { s.NewSpace("demo", "") }, lacks...)
	f.server.Answer(api.MethodGitRepos, func(json.RawMessage) (any, string) {
		return api.GitRepos{Root: "/work/shop-api", Repos: []string{""}}, ""
	})
	f.server.Answer(api.MethodOverviewLarge, func(json.RawMessage) (any, string) { return answer, "" })
	sp, tab := f.client.Tab()
	f.server.Describe(api.Pane{ID: tab.Pane.ID, Status: api.StatusRunning, Dir: "/work/shop-api"})
	f.server.SetGit(sp.ID, api.Git{Branch: "main"})
	for range 3 {
		f.settle()
	}
	return f
}

func (f *fixture) statusLine() string {
	lines := strings.Split(f.text(), "\n")
	return lines[len(lines)-1]
}

func TestStatusSignOfLargeFiles(t *testing.T) {
	answer := api.OverviewLarge{Revision: "1", Files: 3, Functions: 2}
	for _, width := range []int{40, 100, 160} {
		f := largeStatus(t, width, answer)
		if !strings.Contains(f.statusLine(), "▲ 5") {
			t.Errorf("%d: %q", width, f.statusLine())
		}
		f.snapshot("large_status" + strconv.Itoa(width))
	}

	f := largeStatus(t, 100, answer)
	name, sentence, _ := f.model.statusTip(statusLargeFiles)
	if name != largeName || sentence != "5 over their limit in shop-api" {
		t.Errorf("tip %q %q", name, sentence)
	}
	sp, _ := f.client.Tab()
	f.server.Large(sp.ID, api.OverviewLargeNews{Revision: "2", Files: 1})
	f.settle()
	if !strings.Contains(f.statusLine(), "▲ 1") {
		t.Errorf("after news %q", f.statusLine())
	}
	f.server.Large(sp.ID, api.OverviewLargeNews{Revision: "off", Off: true})
	f.settle()
	if strings.Contains(f.statusLine(), "▲") {
		t.Errorf("switched off %q", f.statusLine())
	}
}

func TestStatusSignOfLargeFilesStaysAway(t *testing.T) {
	for name, f := range map[string]*fixture{
		"none": largeStatus(t, 100, api.OverviewLarge{Revision: "1"}),
		"off":  largeStatus(t, 100, api.OverviewLarge{Off: true, Revision: "off"}),
		"old":  largeStatus(t, 100, api.OverviewLarge{Revision: "1", Files: 2}, proto.CapLargeFiles),
	} {
		if strings.Contains(f.statusLine(), "▲") {
			t.Errorf("%s: %q", name, f.statusLine())
		}
	}
}
