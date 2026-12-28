package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// answerPath lets the server name path for whatever it is asked about.
func (f *fixture) answerPath(path string) {
	f.server.Answer(api.MethodPathOf, func(json.RawMessage) (any, string) { return api.FullPath{Path: path}, "" })
}

// checkPathMenu opens a menu both ways and takes both entries of it. of is how
// the server is asked for the path, into the pane that gets it.
func checkPathMenu(t *testing.T, f *fixture, surface, of, into string, entries ...string) {
	t.Helper()
	const path = `/work/it's "a" Büro`
	f.answerPath(path)
	for _, open := range []func(string){f.rightClick, f.longPress} {
		open(surface)
		f.wantEntries(entries...)
		f.copies = nil
		f.choose("Copy path")
		f.want("path.of " + of)
		if !slices.Equal(f.copies, []string{path}) {
			t.Errorf("%s: copied %q", surface, f.copies)
		}
		i := slices.IndexFunc(entries, func(e string) bool { return len(e) > 6 && e[:6] == "Insert" })
		if i < 0 {
			continue
		}
		open(surface)
		f.choose(entries[i])
		quoted, _ := json.Marshal(path)
		f.want("path.of "+of, fmt.Sprintf(`pane.paste {"pane":%q,"text":%s,"path":true}`, into, quoted))
		if said := f.model.hint.said(); said != "Inserted "+path {
			t.Errorf("%s: said %q", surface, said)
		}
	}
}

func TestPathMenus(t *testing.T) {
	const insert = "Insert path into shell"
	f := start(t, wide, 24, spacesNamed("api"))
	sp := f.space("api").ID
	pane := string(f.paneIDs()[0])
	_, tab := f.client.Tab()
	checkPathMenu(t, f, "space:"+string(sp), fmt.Sprintf(`{"space":%q}`, sp), pane,
		"Copy path", insert, "Pin to top", "Rename", "New agent", "Close")
	checkPathMenu(t, f, "tab:"+string(tab.ID), fmt.Sprintf(`{"pane":%q}`, pane), pane,
		"New tab", "Rename", "Copy path", "Close")
	checkPathMenu(t, f, "pane:"+pane, fmt.Sprintf(`{"pane":%q}`, pane), pane,
		"Copy path", "Save as snippet", "Snippets", "Rename pane", "Split right", "Split left", "Split up", "Split down", "Move to…", "Last group",
		"Clear screen", "Send right-clicks to pane", "Close pane")
}

func TestAgentMenu(t *testing.T) {
	f := start(t, wide, 24, spacesNamed("api"))
	_, tab := f.client.Tab()
	id := f.agent(tab, "claude", api.AgentWorking)
	f.on("agentstab")
	of := fmt.Sprintf(`{"pane":%q}`, id)
	checkPathMenu(t, f, "agent:"+string(id), of, string(id),
		"Go to agent", "Copy path", "Insert path into claude", "Rename tab")
	f.rightClick("agent:" + string(id))
	f.choose("Rename tab")
	f.settle()
	f.typeText("x")
	f.press("enter")
	if got := f.requests(); len(got) != 1 || got[0][:10] != "tab.rename" {
		t.Errorf("rename asks for %q", got)
	}
}

func TestAgentMenuInTheNarrowView(t *testing.T) {
	f, id := tapped(t)
	f.on("switch")
	f.on("agentstab")
	f.longPress("sw:agent:" + string(id))
	f.wantEntries("Go to agent", "Copy path", "Insert path into shell", "Rename tab")
	f.press("esc")
	f.on("switch")
	f.rightClick("sw:agent:" + string(id))
	f.choose("Go to agent")
	f.want(fmt.Sprintf(`pane.focus {"id":%q}`, id))
}

func TestPathWithControlCharactersGoesNowhere(t *testing.T) {
	for _, path := range []string{"/a\nb", "/a\rb", "/a\x1b[31m", "/a\x7f", "/a\u009bb", "/a\u2028b"} {
		f := start(t, wide, 24, spacesNamed("api"))
		f.answerPath(path)
		for _, label := range []string{"Copy path", "Insert path into shell"} {
			f.rightClick("space:" + string(f.space("api").ID))
			f.choose(label)
			if got := f.requests(); len(got) != 1 || len(f.copies) != 0 || f.model.hint.said() != badPathText {
				t.Errorf("%q, %s: asked %q, copied %q", path, label, got, f.copies)
			}
		}
	}
}

func TestNoInsertForAnotherMachine(t *testing.T) {
	f := start(t, wide, 24, func(s *state.Session) {
		spacesNamed("api", "far")(s)
		s.Spaces[1].Host = "other"
	})
	far := f.space("far").ID
	f.rightClick("space:" + string(far))
	f.wantEntries("Copy path", "Pin to top", "Rename", "Open beside", "New agent", "Close")
}
