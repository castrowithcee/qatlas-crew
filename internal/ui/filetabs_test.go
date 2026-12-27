package ui

import (
	"fmt"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func fileOf(dir, path string) state.Content {
	return state.Content{Kind: state.KindFile, Dir: dir, Path: path}
}

func TestNamesOfFileTabs(t *testing.T) {
	s := state.New()
	sp, _ := s.FindSpace(s.NewSpace("work", ""))
	group, err := s.AddGroup(sp.ID, "topic", "/tree", "b")
	if err != nil {
		t.Fatal(err)
	}
	want := map[state.ID]string{}
	for _, one := range []struct {
		shows state.Content
		group state.ID
		name  string
	}{
		{fileOf("/work", "README.md"), "", "README.md"},
		{fileOf("/work", "a/main.go"), "", "main.go · a"},
		{fileOf("/work", "x/cmd/main.go"), "", "main.go · x/cmd"},
		{fileOf("/work", "y/cmd/main.go"), "", "main.go · y/cmd"},
		{fileOf("/", "main.go"), "", "main.go · /"},
		{fileOf("/tree", "main.go"), group, "main.go · topic"},
		{fileOf("/tree", "go.mod"), group, "go.mod"},
		{fileOf(`C:\etc`, "hosts"), "", "hosts"},
	} {
		id, err := s.NewTabOf(one.shows, sp.ID, "", "", one.group)
		if err != nil {
			t.Fatal(err)
		}
		want[id] = one.name
	}
	for _, tab := range sp.Tabs {
		if tab.Kind != state.KindFile {
			continue
		}
		if got := TabName(nil, sp, tab); got != want[tab.ID] {
			t.Errorf("%s in %s is called %q, want %q", tab.Path, tab.Dir, got, want[tab.ID])
		}
	}
}

// withFiles has two files open beside the terminal, the second one in front.
func withFiles(t *testing.T, width int) (*fixture, []*workArea) {
	t.Helper()
	f := startNarrow(t, width, 20, onePane)
	made := f.each()
	for _, path := range []string{"cmd/main.go", "docs/main.go"} {
		f.model.client.Ordered(func() {
			sp, tab := f.client.Tab()
			f.model.openTab(api.TabOpen{Kind: state.KindFile, Space: sp.ID, Group: tab.Group, Path: path}, nil)
		})
		f.settle()
	}
	if len(*made) != 2 {
		t.Fatalf("%d areas", len(*made))
	}
	return f, *made
}

func TestUnsavedFilesShowInTheirTabs(t *testing.T) {
	f, made := withFiles(t, 160)
	f.shows(false, "●")
	made[0].work = WorkStored // of the hidden tab
	f.settle()
	f.shows(true, "▯ ● main.go · cmd", "▯ main.go · docs")

	_, tab := f.client.Tab()
	f.rightClick("tab:" + string(tab.ID))
	f.requests()
	f.choose("Copy path")
	f.want(fmt.Sprintf(`path.of {"space":%q,"path":"docs/main.go"}`, tab.ID))

	made[0].work = WorkAtRisk
	f.server.Change(func(s *state.Session) { closeTab(s, s.Spaces[0].Tabs[1].ID) })
	f.settle()
	f.asks("main.go was closed")
	f.shows(true, "/work/cmd/main.go")
	f.press("enter")
	if _, now := f.client.Tab(); now.Path != "cmd/main.go" || f.model.unsaved(now.ID) != WorkAtRisk {
		t.Errorf("now %+v", now)
	}
}

func TestAFileInTheNarrowViewLeadsToTheList(t *testing.T) {
	f, made := withFiles(t, 44)
	made[1].work = WorkPending
	f.settle()
	f.shows(true, "● main.go · docs", "‹ Files")
	f.on("back")
	f.settle()
	if f.shownKind() != state.KindFiles {
		t.Errorf("shows %q", f.shownKind())
	}
	f.shows(true, "‹ Terminal")
}
