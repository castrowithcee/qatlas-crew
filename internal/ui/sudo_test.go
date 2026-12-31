package ui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

const rightPassword, wrongPassword = "hunter-moon", "hunter-sun"

// sudoOf imitates the sudo of a server. It is touched only between answers.
type sudoOf struct {
	keep   string
	open   bool
	starts int
}

func sudoOn(s *clienttest.Server) *sudoOf {
	r := &sudoOf{}
	s.Answer(api.MethodSudoStart, func(raw json.RawMessage) (any, string) {
		var p api.SudoStart
		_ = json.Unmarshal(raw, &p)
		r.keep, r.open = p.Keep, false
		r.starts++
		return api.SudoState{Status: api.SudoAsksPassword, Keep: r.keep}, ""
	})
	s.Answer(api.MethodSudoAnswer, func(raw json.RawMessage) (any, string) {
		var p api.SudoAnswer
		if _ = json.Unmarshal(raw, &p); string(p.Password) != rightPassword {
			return api.SudoState{Status: api.SudoAsksPassword, Again: true, Keep: r.keep}, ""
		}
		r.open = true
		return api.SudoState{Status: api.SudoOpen, Keep: r.keep}, ""
	})
	s.Answer(api.MethodSudoStop, func(json.RawMessage) (any, string) { r.open = false; return nil, "" })
	return r
}

// refuse is the error of a request that needs sudo, "" for none.
func (r *sudoOf) refuse(sudo bool) string {
	switch {
	case !sudo:
		return api.CodeNoRights
	case !r.open:
		return api.CodeSudoClosed
	}
	r.open = r.keep != api.SudoOnce
	return ""
}

func (f *fleet) password(secret string) {
	f.t.Helper()
	if f.model.secret == nil {
		f.t.Fatalf("no question for a password\n%s", f.screen())
	}
	f.send(tea.PasteMsg{Content: secret + "\n"}, tea.KeyPressMsg{Code: tea.KeyEnter})
	f.settle()
}

// guarded is alone with the file b.txt, which only root may read.
func guarded(t *testing.T) (*fleet, *sudoOf) {
	t.Helper()
	f := alone(t, map[string]string{"a.txt": "a", "b.txt": "b", "sub": clienttest.Folder})
	r := f.guards("/srv/b.txt")
	f.takes("a.txt", "b.txt")
	return f, r
}

// guards leaves what becomes of a path of the machine one to root.
func (f *fleet) guards(path string) *sudoOf {
	disk, server := f.disk("one"), f.servers["one"]
	disk.Refuse(path, "no permission")
	r := sudoOn(server)
	server.Around(api.MethodFilesJobRead, func(was clienttest.Answer) clienttest.Answer {
		return func(raw json.RawMessage) (any, string) {
			out, code := was(raw)
			if j, ok := out.(api.FileJob); ok {
				j.NoRights = j.LeftCount > 0
				out = j
			}
			return out, code
		}
	})
	server.Around(api.MethodFilesJobAgain, func(was clienttest.Answer) clienttest.Answer {
		return func(raw json.RawMessage) (any, string) {
			var p api.FileJobAgain
			if _ = json.Unmarshal(raw, &p); p.Sudo {
				if code := r.refuse(true); code != "" {
					return nil, code
				}
				disk.Refuse(path, "")
			}
			return was(raw)
		}
	})
	return r
}

func TestCopyingGoesOnWithSudo(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, r := guarded(t)
		f.pastes("sub")
		if s := f.model.secret; s == nil || s.lines[0] != "Copy 2 entries to /srv/sub" || !slices.Contains(s.lines, "Machine: one") {
			t.Fatalf("%+v", s)
		}
		f.offers("") // not before all is done
		f.password(wrongPassword)
		if s := f.model.secret; s == nil || s.problem != "Wrong password, try again." {
			t.Fatalf("%+v", s)
		}
		f.has("one", map[string]string{"/srv/sub/a.txt": "a", "/srv/sub/b.txt": ""})
		f.password(rightPassword)
		f.has("one", map[string]string{"/srv/sub/a.txt": "a", "/srv/sub/b.txt": "b"})
		f.offers("2 entries copied to sub")
		if r.starts != 1 || len(f.model.undos.steps) != 1 || f.model.transfers.unseen != "" {
			t.Errorf("%d questions, %d changes to undo, %q", r.starts, len(f.model.undos.steps), f.model.transfers.unseen)
		}
		f.undoes()
		f.has("one", map[string]string{"/srv/sub/a.txt": "", "/srv/sub/b.txt": ""})

		f.disk("one").Refuse("/srv/b.txt", "no permission")
		f.pastes("sub") // while sudo is open
		f.has("one", map[string]string{"/srv/sub/b.txt": "b"})
		if r.starts != 1 {
			t.Errorf("asked %d times", r.starts)
		}
	})
}

func TestGivingUpSudoKeepsWhatIsCopied(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, r := guarded(t)
		f.pastes("sub")
		f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
		f.settle()
		f.offers("a.txt copied to sub")
		f.has("one", map[string]string{"/srv/sub/a.txt": "a", "/srv/sub/b.txt": ""})
		if f.model.transfers.unseen != "Copy incomplete" || r.open {
			t.Errorf("%q, open %t", f.model.transfers.unseen, r.open)
		}
		f.send(does((*Model).showTransfers))
		f.sees("b.txt: no permission", true)
		f.on("transfer:" + transferRetry)
		f.settle()
		f.password(rightPassword)
		f.has("one", map[string]string{"/srv/sub/b.txt": "b"})
		f.offers("2 entries copied to sub")
	})
}

// A sudo that the server has ended without telling is asked for once more. What was copied can still be undone.
func TestCopyingWithASudoThatIsClosedByNow(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, r := guarded(t)
		f.servers["one"].Around(api.MethodSudoAnswer, func(was clienttest.Answer) clienttest.Answer {
			return func(raw json.RawMessage) (any, string) {
				out, code := was(raw)
				r.open = false
				return out, code
			}
		})
		f.model.client.Sudo.Open = true
		f.pastes("sub")
		if r.starts != 1 {
			t.Fatalf("asked %d times", r.starts)
		}
		f.password(rightPassword)
		if j := f.job(); r.starts != 1 || j.State != transfer.Failed {
			t.Errorf("asked %d times, %+v", r.starts, j)
		}
		f.offers("a.txt copied to sub")
	})
}

// A machine may refuse all of it before it starts. A move that is a part of something with sudo has it from the start.
func TestCopyingThatNeedsSudoToBegin(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := alone(t, map[string]string{"a.txt": "a", "sub": clienttest.Folder})
		f.model.side.SudoKeep = func() string { return api.SudoOnce }
		r := sudoOn(f.servers["one"])
		f.servers["one"].Around(api.MethodFilesCopy, func(was clienttest.Answer) clienttest.Answer {
			return func(raw json.RawMessage) (any, string) {
				var p api.FilesCopy
				_ = json.Unmarshal(raw, &p)
				if code := r.refuse(p.Sudo); code != "" {
					return nil, code
				}
				return was(raw)
			}
		})
		f.takes("a.txt")
		f.pastes("sub")
		f.password(rightPassword)
		f.has("one", map[string]string{"/srv/sub/a.txt": "a"})
		f.offers("a.txt copied to sub")

		r.open = true // as after a question of the first part
		at := []api.FilesAt{{Root: "/srv", Path: "a.txt"}}
		f.host(func(h areaHost) { h.MoveFiles(at, api.FilesAt{Root: "/srv", Path: "mnt"}, true) })
		f.has("one", map[string]string{"/srv/mnt/a.txt": "a", "/srv/a.txt": ""})
		if r.starts != 1 {
			t.Errorf("asked %d times", r.starts)
		}
	})
}

func TestUndoWithSudoOnAnotherMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := alone(t, map[string]string{"a.txt": "a", "sub": clienttest.Folder})
		r := sudoOn(f.servers["one"])
		f.servers["one"].Around(api.MethodFilesUndo, func(was clienttest.Answer) clienttest.Answer {
			return func(raw json.RawMessage) (any, string) {
				var p api.FilesUndo
				_ = json.Unmarshal(raw, &p)
				if code := r.refuse(p.Sudo); code != "" {
					return nil, code
				}
				return was(raw)
			}
		})
		f.takes("a.txt")
		f.pastes("sub")
		f.goTo("two")
		f.send(does((*Model).clickUndo))
		f.settle()
		if s := f.model.secret; s == nil || !slices.Contains(s.lines, "Machine: one") {
			t.Fatalf("%+v", s)
		}
		f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
		f.settle()
		f.sees("Not undone: it was done with sudo", true)
		f.send(does((*Model).clickUndo))
		f.settle()
		f.password(rightPassword)
		f.has("one", map[string]string{"/srv/sub/a.txt": ""})
	})
}

// What the user types is not taken for a password that they were not asked for yet.
func TestCopyingAsksForSudoOnceTheKeyboardIsFree(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, r := guarded(t)
		f.send(does(func(m *Model) { m.show(&dialog{title: "Something else", buttons: []string{"OK"}}) }))
		f.pastes("sub")
		if f.model.secret != nil || r.starts != 0 {
			t.Error("it asks at once")
		}
		f.sees("Copy waits for sudo", true)
		f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
		f.settle()
		f.password(rightPassword)
		f.offers("2 entries copied to sub")
	})
}

// An older server says only that something is left.
func TestCopyingOnAnOlderServerAsksForNoSudo(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := alone(t, map[string]string{"a.txt": "a", "sub": clienttest.Folder})
		r := sudoOn(f.servers["one"])
		f.disk("one").Refuse("/srv/a.txt", "no permission")
		f.takes("a.txt")
		f.pastes("sub")
		if r.starts != 0 || f.job().Trouble != 1 {
			t.Errorf("asked %d times, %+v", r.starts, f.job())
		}
	})
}

// Two things that need sudo at the same time ask one after the other, and one password is enough.
func TestSudoAsksForOneAtATime(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := alone(t, nil)
		r := sudoOn(f.servers["one"])
		var got []string
		wait := func(name string) Unlock {
			return Unlock{About: name, Verb: "Do", Run: func(fresh bool) {
				got = append(got, name)
				if fresh {
					got = append(got, "fresh")
				}
			}, Fail: func(why string) { got = append(got, name+" failed"+why) }}
		}
		f.opened()
		both := func(m *Model) {
			h := areaHost{m, m.activeArea()}
			h.WithSudo(wait("one"))
			h.WithSudo(wait("two"))
		}
		f.send(does(both))
		f.settle()
		f.password(rightPassword)
		if want := []string{"one", "fresh", "two"}; !slices.Equal(got, want) || r.starts != 1 {
			t.Errorf("%q after %d questions", got, r.starts)
		}
		f.send(does(func(m *Model) { m.client.StopSudo(func(error) {}) }))
		got = nil
		f.send(does(both))
		f.settle()
		f.goTo("two") // where nobody waits for it
		f.pass(time.Second)
		if want := []string{"one failed", "two failed"}; !slices.Equal(got, want) || f.model.secret != nil || f.model.sudo.asks != nil {
			t.Errorf("%q", got)
		}
	})
}

// rootsBin is binned with entries of root, which only requests with sudo reach.
func rootsBin(f *fixture) (*binOf, *sudoOf) {
	b, r := binned(f), sudoOn(f.server)
	b.list = b.list[:2]
	own := slices.Clone(b.list)
	ofRoot := api.TrashEntry{TrashEntryAt: api.TrashEntryAt{ID: "r", From: "/etc/app/service.conf", Root: true}, Name: "service.conf",
		Kind: api.FileKindFile, Deleted: f.model.now().Add(-time.Hour).UnixMilli()}
	b.list = append(b.list, ofRoot)
	f.server.Around(api.MethodTrashList, func(was clienttest.Answer) clienttest.Answer {
		return func(raw json.RawMessage) (any, string) {
			var p api.TrashList
			if _ = json.Unmarshal(raw, &p); p.Sudo {
				if code := r.refuse(true); code != "" {
					return nil, code
				}
				return was(raw)
			}
			out := api.Trash{Entries: []api.TrashEntry{}}
			for _, e := range b.list {
				if slices.Contains(own, e) {
					out.Entries = append(out.Entries, e)
				}
			}
			return out, ""
		}
	})
	for _, method := range []string{api.MethodTrashRestore, api.MethodTrashErase} {
		f.server.Around(method, func(was clienttest.Answer) clienttest.Answer {
			return func(raw json.RawMessage) (any, string) {
				if strings.Contains(string(raw), `"root":true`) {
					if code := r.refuse(strings.Contains(string(raw), `"sudo":true`)); code != "" {
						return nil, code
					}
				}
				return was(raw)
			}
		})
	}
	return b, r
}

func (f *fixture) password(secret string) {
	f.t.Helper()
	f.asks("Password for sudo")
	f.send(tea.PasteMsg{Content: secret + "\n"})
	f.press("enter")
	f.settle()
}

func TestTrashShowsThatOfRootWhileSudoIsOpen(t *testing.T) {
	for name, size := range map[string][2]int{"trash_root": {wide, 30}, "trash_root_narrow": {40, 30}} {
		t.Run(name, func(t *testing.T) {
			f := startSide(t, size[0], size[1], &Sidebar{Narrow: func() int { return 50 }}, threeTabs)
			now := f.model.now
			f.model.now = func() time.Time { return now().UTC() }
			_, r := rootsBin(f)
			f.model.showTrash()
			f.settle()
			f.lacks("Trash of root")
			f.press("esc")
			f.model.client.Sudo.Open, r.open = true, true
			f.model.showTrash()
			f.settle()
			f.snapshot(name)
		})
	}
}

func TestTrashOfRootAsksAgainForSudo(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	b, r := rootsBin(f)
	f.model.client.Sudo.Open, r.open = true, true
	f.model.showTrash()
	f.settle()
	r.open = false
	f.press("down")
	f.press("down")
	f.press("enter")
	f.settle()
	f.asks("Password for sudo")
	f.says("Restore /etc/app/service.conf")
	f.press("esc")
	f.settle()
	f.asks(trashTitle)
	f.says("Not restored: service.conf: only sudo reaches the trash of root")
	if len(b.back) != 0 || b.ids() != "1 2 r" {
		t.Fatalf("%+v leaves %q", b.back, b.ids())
	}

	f.model.client.Sudo.Open, r.open = true, true
	f.press("esc")
	f.model.showTrash()
	f.settle()
	f.press("down")
	f.press("down")
	f.press("enter")
	f.settle()
	f.says("Restored /etc/app/service.conf")
	if b.ids() != "1 2" || r.starts != 1 {
		t.Errorf("left %q after %d questions", b.ids(), r.starts)
	}
}

// With --remote the password is for the sudo of the other machine.
func TestSudoNamesTheRemoteMachine(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	f.model.side.Host = "build"
	_, r := rootsBin(f)
	f.model.client.Sudo.Open, r.open = true, true
	f.model.showTrash()
	f.settle()
	r.open = false
	f.press("down")
	f.press("down")
	f.press("enter")
	f.settle()
	f.asks("Password for sudo")
	f.says("Machine: build")
}

func TestEmptySaysWhatIsOfRoot(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	b, r := rootsBin(f)
	f.model.client.Sudo.Open, r.open = true, true
	f.model.showTrash()
	f.settle()
	f.press("ctrl+e")
	f.says("3 entries on this machine are deleted for good.")
	f.says("Of them, 1 lies in the trash of root.")
	r.open = false
	f.press("enter")
	f.settle()
	f.password(rightPassword)
	f.asks(trashTitle)
	if len(b.list) != 0 || len(b.erased) != 1 || r.starts != 1 {
		t.Errorf("left %q, %d requests, %d questions", b.ids(), len(b.erased), r.starts)
	}
}

// An older server is not asked for a trash it does not know.
func TestTrashOfAnOlderServerIsListedWithoutSudo(t *testing.T) {
	f := startSide(t, wide, 30, &Sidebar{}, threeTabs, proto.CapFilesSudo)
	_, r := rootsBin(f)
	f.model.client.Sudo.Open, r.open = true, true
	f.model.showTrash()
	f.settle()
	f.says("notes.txt")
	f.lacks("Trash of root")
}
