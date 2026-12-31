package ui

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// reposArea and summaryArea stand for the areas the status line opens.
type reposArea struct{ testArea }

func (*reposArea) ShowRepo(state.ID, string) {}

type summaryArea struct{ testArea }

func (*summaryArea) SumsRepos() {}

var statusStands = map[string]api.PaneGit{
	"dirty": {Git: &api.Git{Branch: "main", Upstream: true, Files: 2, Added: 12, Removed: 3, Ahead: 1, Behind: 2}},
	"clean": {Git: &api.Git{Branch: "feature/round-the-total-only-once", Upstream: true}},
	"local": {Git: &api.Git{Branch: "topic", Files: 1}},
	"repos": {Folder: &api.GitFolder{Repos: 12, Files: 31, Dirty: 4, Unpushed: 2, Unpulled: 1}},
	"plain": {},
}

func (f *fixture) stand(at api.PaneGit) {
	f.t.Helper()
	_, tab := f.client.Tab()
	at.Pane, at.Dir = tab.Key(), "/home/ann/repos/shop\x1b-api"
	f.server.SetPaneGit(at)
	f.settle()
}

// statusRow is the last row of the screen.
func (f *fixture) statusRow() string {
	lines := strings.Split(strings.TrimSuffix(f.screen(), "\n"), "\n")
	return lines[len(lines)-1]
}

func startStatus(t *testing.T, width int) (*fixture, *reposArea, *summaryArea) {
	t.Helper()
	f := start(t, width, 8, onePane)
	f.model.home = "/home/ann"
	git := &reposArea{testArea{title: "Git"}}
	sum := &summaryArea{testArea{title: "Overview"}}
	f.offer(sum, git)
	return f, git, sum
}

func TestStatusLineScreens(t *testing.T) {
	for _, width := range []int{70, 100, 160} {
		for name, at := range statusStands {
			t.Run(fmt.Sprintf("%s %d", name, width), func(t *testing.T) {
				f, _, _ := startStatus(t, width)
				f.agent(f.client.Spaces()[0].Tabs[0], "claude", api.AgentIdle)
				f.stand(at)
				f.snapshot("status_" + name + "_" + strconv.Itoa(width))
			})
		}
	}
}

// The folder and the version give way to "Edit prompt", which a pane without an agent does not have.
func TestStatusLinePromptButton(t *testing.T) {
	for _, width := range []int{70, 80, 120} {
		f, _, _ := startStatus(t, width)
		f.model.side.Updates = &Updates{Running: "1.0.0"}
		f.stand(statusStands["dirty"])
		f.mustHave(false, "status:prompt")
		f.agent(f.client.Spaces()[0].Tabs[0], "claude", api.AgentIdle)
		if got := f.textOf("status:prompt"); got != " ✎ Edit prompt " {
			t.Errorf("%d: got %q", width, got)
		}
		f.mustHave(false, "prompt")
		if row := f.statusRow(); strings.Contains(row, "1.0.0") == (width == 70) || !strings.Contains(row, "to pull") {
			t.Errorf("%d: got %q", width, row)
		}
		f.snapshot("status_prompt_" + strconv.Itoa(width))
	}
}

func TestStatusLineFollowsThePaneAndItsStand(t *testing.T) {
	f, _, _ := startStatus(t, 160)
	f.stand(statusStands["dirty"])
	for _, want := range []string{"⎇ main  2 changes +12 −3", "↑1 to push", "↓2 to pull", "~/repos/shop-api"} {
		if !strings.Contains(f.statusRow(), want) {
			t.Errorf("no %q in %q", want, f.statusRow())
		}
	}
	f.stand(statusStands["local"]) // no upstream
	if row := f.statusRow(); strings.Contains(row, "pushed") || !strings.Contains(row, "1 change ") {
		t.Errorf("got %q", row)
	}
	f.stand(statusStands["clean"])
	if row := f.statusRow(); !strings.Contains(row, "clean  pushed") {
		t.Errorf("got %q", row)
	}
	other := statusStands["clean"]
	other.Pane, other.Dir = "pn_gone", "/elsewhere"
	f.server.SetPaneGit(other)
	if f.settle(); strings.Contains(f.statusRow(), "⎇") || strings.Contains(f.statusRow(), "/elsewhere") {
		t.Errorf("the stand of another pane shows: %q", f.statusRow())
	}
	f.mustHave(false, "status:repo")
}

func TestStatusLineClicks(t *testing.T) {
	f, git, sum := startStatus(t, 100)
	f.stand(statusStands["dirty"])
	f.on("status:repo")
	f.settle()
	if a := f.model.activeArea(); a == nil || a.Area != Area(git) {
		t.Error("Git is not open")
	}
	f.stand(statusStands["repos"])
	f.on("status:folder")
	f.settle()
	if a := f.model.activeArea(); a == nil || a.Area != Area(sum) {
		t.Error("the overview is not open")
	}
	f.on("actions")
	if list, ok := f.model.pop.(*searchList); !ok || list.title != actionsTitle {
		t.Errorf("open is %T", f.model.pop)
	}
}

func TestStatusLineGivesItsRowBack(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	rows := f.model.room.Rows
	f.press("ctrl+b", "s")
	f.server.Requests()
	f.on("setting:2") // the switch of the status line
	f.want("config.reload", resize(f.model.room.Cols, rows+1))
	f.wantFile(path, settingsFile+"status_line: false\n")
	f.press("esc")
	if f.model.layout().status.Height != 0 {
		t.Error("the status line is still there")
	}

	f.send(keys("ctrl+b", "f")...)
	f.want(resize(wide, 23))
}

func TestNarrowViewHasNoStatusLine(t *testing.T) {
	if size := PaneRoom(50, 20, &Sidebar{}); size != PaneRoom(50, 20, &Sidebar{StatusLine: func() bool { return false }}) {
		t.Errorf("the narrow view has %+v", size)
	}
}

// Full screen keeps the line, with the setting off too, and one click on its way out leads back.
func TestFullScreenStatusLine(t *testing.T) {
	for _, c := range []struct {
		name          string
		width, height int
		off           bool
	}{
		{"wide", 100, 8, false}, {"off", 100, 8, true}, {"little room", 70, 8, false},
		{"narrow", 40, 8, false}, {"two rows", 100, 2, false}, {"one row", 40, 1, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			side := &Sidebar{StatusLine: func() bool { return !c.off }, Updates: &Updates{Running: "1.0.0"}}
			f := startSide(t, c.width, c.height, side, onePane)
			f.stand(statusStands["dirty"])
			f.agent(f.client.Spaces()[0].Tabs[0], "claude", api.AgentIdle)
			before := f.model.room
			f.model.do("fullscreen")
			f.settle()
			if got := f.model.room; got.Cols != c.width || got.Rows != max(c.height-1, 1) {
				t.Errorf("the panes have %+v", got)
			}
			way := " " + look.Labeled(f.model.iconStyles(), "Exit full screen") + " "
			if row := f.statusRow(); !strings.HasPrefix(row, way) {
				t.Errorf("got %q", row)
			}
			if strings.Contains(f.screen(), "1.0.0") && c.width < 100 {
				t.Errorf("the version stays: %q", f.statusRow())
			}
			if c.width == 100 && c.height == 8 {
				f.snapshot("full_status_" + strconv.Itoa(c.width) + map[bool]string{true: "_off"}[c.off])
			}
			x := 1
			if f.model.narrow() {
				x = c.width - 1 // anywhere on the line
			}
			f.tap(x, c.height-1)
			f.settle()
			if f.model.full || f.model.room != before {
				t.Errorf("not back: %+v, want %+v", f.model.room, before)
			}
		})
	}
}

func TestGitTitleCountsTheChanges(t *testing.T) {
	f, _, _ := startStatus(t, 100)
	row := func() string { return strings.Split(f.screen(), "\n")[1] }
	space := f.client.Spaces()[0].ID
	git := f.model.iconStyles().Icon(look.ActionIcon("Git"))
	f.server.SetGit(space, api.Git{Branch: "main", Files: 3})
	if f.settle(); !strings.Contains(row(), " "+git+" 3 ") || strings.Count(row(), " 3 ") != 1 {
		t.Errorf("got %q", row())
	}
	f.server.SetGit(space, api.Git{Branch: "main"})
	if f.settle(); strings.Contains(row(), git+" 0") || !strings.Contains(row(), " "+git+" ") {
		t.Errorf("got %q", row())
	}
	f.server.SetGit(space, api.Git{})
	f.server.SetFolder(space, api.GitFolder{Repos: 2, Files: 31})
	if f.settle(); !strings.Contains(row(), " "+git+" 31 ") {
		t.Errorf("got %q", row())
	}
}
