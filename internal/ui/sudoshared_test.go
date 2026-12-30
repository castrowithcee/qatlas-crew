package ui

import (
	"encoding/json"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
)

var inSrv = api.SudoShared{Question: "q", Total: 1, Folders: []api.SharedFolder{{Path: "/srv", Reason: api.SharedEveryone}}}

// asksShared has the machine one ask before the methods do anything with sudo, and returns how often it was answered.
func (f *fleet) asksShared(methods ...string) *int {
	confirmed := 0
	server := f.servers["one"]
	for _, method := range methods {
		server.Around(method, func(was clienttest.Answer) clienttest.Answer {
			return func(raw json.RawMessage) (any, string) {
				var p struct{ Sudo bool }
				if _ = json.Unmarshal(raw, &p); p.Sudo && confirmed == 0 {
					return inSrv, api.CodeSudoShared
				}
				return was(raw)
			}
		})
	}
	server.Answer(api.MethodSudoConfirm, func(json.RawMessage) (any, string) { confirmed++; return nil, "" })
	return &confirmed
}

func (f *fleet) asksForShared(want bool) {
	f.t.Helper()
	if s := f.model.secret; (s != nil && s.title == "Use sudo in a shared folder?") != want {
		f.t.Fatalf("it asks: %t\n%s", !want, f.screen())
	}
}

func TestCopyingIntoASharedFolderAsks(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := guarded(t)
		confirmed := f.asksShared(api.MethodFilesJobAgain)
		f.pastes("sub")
		f.password(rightPassword)
		f.asksForShared(true)
		if !slices.Contains(f.model.secret.lines, "Machine: one") {
			t.Errorf("%q", f.model.secret.lines)
		}
		f.has("one", map[string]string{"/srv/sub/b.txt": ""})
		f.send(tea.KeyPressMsg{Code: tea.KeyTab}, tea.KeyPressMsg{Code: tea.KeyEnter})
		f.settle()
		f.asksForShared(false)
		f.has("one", map[string]string{"/srv/sub/b.txt": "b"})
		if *confirmed != 1 {
			t.Errorf("answered %d times", *confirmed)
		}
	})
}

// Two questions wait for each other, and one that nobody waits for any more goes.
func TestSharedFoldersWaitForThePassword(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := alone(t, nil)
		sudoOn(f.servers["one"])
		f.opened()
		var got []bool
		opened := false
		f.send(does(func(m *Model) {
			h := areaHost{m, m.activeArea()}
			h.WithSudo(Unlock{About: "one", Verb: "Do", Run: func(bool) { opened = true }, Fail: func(string) {}})
		}))
		f.settle()
		for range 2 {
			f.send(does(func(m *Model) { m.askShared(m.client.Client, inSrv, func(yes bool) { got = append(got, yes) }) }))
		}
		f.asksForShared(false)
		f.password(rightPassword)
		f.asksForShared(true)
		f.send(tea.KeyPressMsg{Code: tea.KeyEnter}) // Cancel is chosen at first
		f.settle()
		f.asksForShared(true)
		f.send(tea.KeyPressMsg{Code: tea.KeyLeft}, tea.KeyPressMsg{Code: tea.KeyEnter})
		f.settle()
		f.asksForShared(false)
		if !opened || !slices.Equal(got, []bool{false, true}) {
			t.Errorf("%t, %v", opened, got)
		}
	})
}
