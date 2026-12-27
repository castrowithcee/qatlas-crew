package ui

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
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
	at.Pane, at.Dir = f.client.Focused(), "/home/ann/repos/shop\x1b-api"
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
	git := &reposArea{testArea{title: "Git", available: true}}
	sum := &summaryArea{testArea{title: "Overview", available: true}}
	f.model.areas.list = []Area{sum, git}
	f.send(wakeMsg{})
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
	if f.model.shownArea() != Area(git) {
		t.Error("Git is not open")
	}
	f.stand(statusStands["repos"])
	f.on("status:folder")
	if f.model.shownArea() != Area(sum) {
		t.Error("the overview is not open")
	}
	f.model.closeArea()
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
	f.on("setting:1") // the switch of the status line
	f.want("config.reload", resize(f.model.room.Cols, rows+1))
	f.wantFile(path, settingsFile+"status_line: false\n")
	f.press("esc")
	if f.model.layout().status.Height != 0 {
		t.Error("the status line is still there")
	}

	f.send(keys("ctrl+b", "f")...)
	f.want(resize(wide, 24))
}

func TestFullScreenAndNarrowViewHaveNoStatusLine(t *testing.T) {
	f, _, _ := startStatus(t, 100)
	for _, want := range []int{0, 1} { // in full screen and back
		f.send(keys("ctrl+b", "f")...)
		if got := f.model.layout().status.Height; got != want {
			t.Errorf("the status line has %d rows, want %d", got, want)
		}
	}
	if size := PaneRoom(50, 20, &Sidebar{}); size != PaneRoom(50, 20, &Sidebar{StatusLine: func() bool { return false }}) {
		t.Errorf("the narrow view has %+v", size)
	}
}

func TestGitTitleCountsTheChanges(t *testing.T) {
	f, _, _ := startStatus(t, 100)
	row := func() string { return strings.Split(f.screen(), "\n")[0] }
	space := f.client.Spaces()[0].ID
	f.server.SetGit(space, api.Git{Branch: "main", Files: 3})
	if f.settle(); !strings.Contains(row(), " Git 3 ") || strings.Contains(row(), "Overview 3") {
		t.Errorf("got %q", row())
	}
	f.server.SetGit(space, api.Git{Branch: "main"})
	if f.settle(); strings.Contains(row(), "Git 0") || !strings.Contains(row(), " Git ") {
		t.Errorf("got %q", row())
	}
	f.server.SetGit(space, api.Git{})
	f.server.SetFolder(space, api.GitFolder{Repos: 2, Files: 31})
	if f.settle(); !strings.Contains(row(), " Git 31 ") {
		t.Errorf("got %q", row())
	}
}
