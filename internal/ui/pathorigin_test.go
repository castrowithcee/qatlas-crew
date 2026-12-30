package ui

import (
	"encoding/json"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func pastedPath(id state.ID, text string) string {
	return `pane.paste {"pane":"` + string(id) + `","text":"` + text + `"}`
}

func TestPathFromAnotherMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.servers["one"].Answer(api.MethodPathOf, func(json.RawMessage) (any, string) { return api.FullPath{Path: "/srv/app/x"}, "" })
		f.goTo("one")
		f.send(does(func(m *Model) {
			m.withPath(api.PathAt{Pane: firstPane}, func(m *Model, path string) { m.copyPath(m.machine.now, path) })
		}))
		f.settle()
		paste := tea.PasteMsg{Content: "/srv/app/x\n"}
		f.quiet()
		f.send(paste) // where it is from
		f.wants("one", pastedPath(f.model.client.Focused(), `/srv/app/x\n`))

		f.goTo("")
		f.quiet()
		f.send(paste)
		f.sees("It is from one, and this pane is on this machine", true)
		f.wants("")
		f.send(keys("enter")...)
		f.wants("")
		f.send(paste)
		f.on("choice:0")
		f.settle()
		f.wants("", pastedPath(f.model.client.Focused(), `/srv/app/x\n`))

		f.send(tea.PasteMsg{Content: "make test"})
		f.wants("", pastedPath(f.model.client.Focused(), "make test"))
	})
}

// Where a dropped file is from is not known, so only the machine of the pane is
// named.
func TestDroppedPath(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.send(tea.PasteMsg{Content: "'/home/me/a b.png'"})
		f.sees("Path pasted", false)
		f.goTo("one")
		f.quiet()
		f.send(tea.PasteMsg{Content: "/clear"})
		f.sees("Path pasted", false)
		f.settle()
		f.quiet()
		f.send(tea.PasteMsg{Content: "'/home/me/a b.png'"})
		f.sees("Path pasted on one", true)
		f.wants("one", pastedPath(f.model.client.Focused(), "'/home/me/a b.png'"))
	})
}

func TestPathLike(t *testing.T) {
	for text, want := range map[string]bool{
		"/srv/app": true, "~/notes": true, `C:\Users\me`: true, `"D:/x"`: true, `\\nas\share`: true, "file:///srv/x": true,
		"": false, "/clear": false, "a/b": false, "/srv/a\n/srv/b": false, "echo /srv/a": false, "'": false,
	} {
		if got := pathLike(text); got != want {
			t.Errorf("%q: %t", text, got)
		}
	}
}
