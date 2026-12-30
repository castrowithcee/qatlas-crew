package files

import (
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

func (s *strict) renameRow(from, to string) {
	s.t.Helper()
	s.click("▯ " + from) // a note above the list may name it too
	s.press(tea.Key{Code: tea.KeyF2})
	s.retype(from, to)
}

func (s *strict) retype(from, to string) {
	s.t.Helper()
	for range len(from) {
		s.press(tea.Key{Code: tea.KeyBackspace})
	}
	s.type_(to)
	s.press(enter)
}

type sudoAction struct {
	do    func(s *strict)
	about string
	is    func(s *strict, done bool)
}

// sudoActions are the ways to start each action, on what is of root.
func sudoActions() map[string]sudoAction {
	gone := func(name string) func(*strict, bool) { return func(s *strict, done bool) { s.has(name, !done) } }
	comes := func(name string) func(*strict, bool) { return func(s *strict, done bool) { s.has(name, done) } }
	moves := func(s *strict) { s.open("docs/"); s.click("Move here") }
	return map[string]sudoAction{
		"new file, key": {func(s *strict) { s.newFileCalled("new.txt") }, "Create /work/demo/new.txt", comes("new.txt")},
		"new folder, menu": {func(s *strict) { s.rightClick("notes.txt"); s.choose("New folder"); s.type_("made"); s.press(enter) },
			"Create /work/demo/made", comes("made")},
		"rename, key":  {func(s *strict) { s.renameRow(mainGo, "z.go") }, "Rename /work/demo/main.go", comes("z.go")},
		"rename, menu": {func(s *strict) { s.rightClick("▯ " + mainGo); s.choose("Rename"); s.retype(mainGo, "z.go") }, "Rename /work/demo/main.go", gone(mainGo)},
		"rename, list of actions": {func(s *strict) {
			s.click("▯ " + mainGo)
			s.click("Actions")
			s.type_("rename")
			s.press(enter)
			s.retype(mainGo, "z.go")
		}, "Rename /work/demo/main.go", gone(mainGo)},
		"delete, key":  {func(s *strict) { s.click("▯ " + mainGo); s.press(delKey) }, "Delete /work/demo/main.go", gone(mainGo)},
		"delete, menu": {func(s *strict) { s.rightClick("▯ " + mainGo); s.choose("Delete") }, "Delete /work/demo/main.go", gone(mainGo)},
		"move, key":    {func(s *strict) { s.ctrlClick("▯ " + mainGo); s.press(ctrl('x')); moves(s) }, "Move /work/demo/main.go", gone(mainGo)},
		"move, menu":   {func(s *strict) { s.rightClick("▯ " + mainGo); s.choose("Move"); moves(s) }, "Move /work/demo/main.go", gone(mainGo)},
	}
}

// Each action on an entry of root asks for the password, by whatever way it is started.
func TestActionsWithSudo(t *testing.T) {
	for name, tt := range sudoActions() {
		t.Run(name, func(t *testing.T) {
			s := strictly(t, api.SudoFiveMinutes, mainGo, "new.txt", "made")
			tt.do(s)
			s.see("Password for sudo", tt.about, "Machine: this machine")
			s.press(esc)
			tt.is(s, false)
			s.see(mainGo) // what is left is named
			if s.shows("OK") {
				s.press(enter)
			} else {
				s.see("Not done, your rights are not enough: ")
			}
			s.gone("Undo ")

			tt.do(s)
			s.enterSecret(mistyped)
			s.see("Wrong password, try again.")
			tt.is(s, false)
			s.enterSecret(typed)
			tt.is(s, true)
			s.gone("Password for sudo", "Could not")
			s.see("Undo", "Sudo is open")

			s.press(ctrl('z')) // while sudo is open
			tt.is(s, false)
			s.see("Undone")
			s.wantQuestions(2)
			tt.do(s)
			tt.is(s, true)
			s.wantQuestions(2)

			s.clock = s.clock.Add(6 * time.Minute)
			s.sudo.open = false
			s.press(ctrl('z'))
			s.see("Password for sudo", "Undo: ")
			s.enterSecret(typed)
			tt.is(s, false)
			s.wantQuestions(3)
		})
	}
}

// What the user may do alone is done first, one question is enough for the rest, and one undo takes back both.
func TestSeveralEntriesAskOnceForSudo(t *testing.T) {
	const first, again = false, true
	at := func(method string, sudo bool, undo string, paths ...string) request {
		return request{method: method, undo: undo, paths: paths, sudo: sudo}
	}
	for name, tt := range map[string]struct {
		do     func(s *strict)
		method string
		root   bool // still in the folder of the list
	}{
		"delete": {func(s *strict) { s.press(delKey) }, api.MethodFilesTrash, false},
		"move":   {func(s *strict) { s.press(ctrl('x')); s.open("docs/"); s.click("Move here") }, api.MethodFilesMove, false},
		"rename": {func(s *strict) {
			s.press(tea.Key{Code: tea.KeyF2}, tea.Key{Code: tea.KeyEnd, Mod: tea.ModCtrl})
			s.type_("x")
			s.press(ctrl('s'))
		}, api.MethodFilesRenameMany, true},
	} {
		t.Run(name, func(t *testing.T) {
			s := strictly(t, api.SudoOnce, "logo.png", mainGo)
			for _, one := range []string{"logo.png", mainGo, "notes.txt"} {
				s.ctrlClick("▯ " + one)
			}
			tt.do(s)
			s.see("2 entries in /work/demo")
			s.gone("Undo")
			s.enterSecret(typed)
			s.gone("Password for sudo", "Not ")
			s.has(mainGo, tt.root)
			all := s.asked[0].paths
			s.wantAsked(at(tt.method, first, "", all...), at(tt.method, again, "u1", slices.DeleteFunc(slices.Clone(all), func(p string) bool { return p == "notes.txt" })...))
			if tt.method != api.MethodFilesRenameMany { // whose imitated undo does nothing
				s.press(ctrl('z'))
				s.enterSecret(typed)
				for _, one := range []string{"logo.png", mainGo, "notes.txt"} {
					s.has(one, true)
				}
				s.wantQuestions(2) // it was open once
			}
		})
	}
}

func TestGivingUpSudoNamesWhatIsLeft(t *testing.T) {
	s := strictly(t, api.SudoFiveMinutes, "logo.png", mainGo)
	for _, one := range []string{"logo.png", mainGo, "notes.txt"} {
		s.ctrlClick("▯ " + one)
	}
	s.press(delKey)
	s.press(esc)
	s.see("Not deleted", "logo.png: no permission", "main.go: no permission", "notes.txt moved to the trash", "Undo")
	s.press(enter)
	s.has(mainGo, true)
	s.press(ctrl('z')) // which took no sudo
	s.has("notes.txt", true)
	s.wantQuestions(1)
}

func TestGivingUpASudoThatIsClosedByNowKeepsWhatIsDone(t *testing.T) {
	s := strictly(t, api.SudoFiveMinutes, "logo.png")
	s.client.Sudo.Open = true
	s.ctrlClick("logo.png")
	s.ctrlClick("notes.txt")
	s.press(delKey)
	s.see("Password for sudo", "Delete /work/demo/logo.png")
	s.press(esc)
	s.see("Not deleted", "logo.png: no permission", "notes.txt moved to the trash")
	s.press(enter)
	s.press(ctrl('z'))
	s.has("notes.txt", true)
}

func TestSudoThatEndsOnTheWayIsNotAskedForAgain(t *testing.T) {
	s := strictly(t, api.SudoFiveMinutes, "logo.png", mainGo)
	s.ends = "logo.png"
	s.ctrlClick("logo.png")
	s.ctrlClick("▯ " + mainGo)
	s.press(delKey)
	s.enterSecret(typed)
	s.see("Not deleted", "logo.png: sudo ended before everything was done", "main.go moved to the trash")
	s.wantQuestions(1)
}

// The client may still take a sudo for open that the server has ended.
func TestSudoThatIsClosedByNowIsAskedFor(t *testing.T) {
	s := strictly(t, api.SudoFiveMinutes, "logo.png", mainGo)
	s.click("▯ " + mainGo)
	s.press(delKey)
	s.enterSecret(typed)
	s.see("Sudo is open")
	s.sudo.open = false
	s.click("logo.png")
	s.press(delKey)
	s.see("Password for sudo", "Delete /work/demo/logo.png")
	s.enterSecret(typed)
	s.has("logo.png", false)

	s.sudo.open = false
	s.press(ctrl('z'))
	s.see("Password for sudo", "Undo: logo.png moved to the trash")
	s.enterSecret(typed)
	s.has("logo.png", true)
	s.wantQuestions(3)
}

// A sudo for one action holds until its questions are answered.
func TestQuestionsOfAnActionKeepItsSudo(t *testing.T) {
	t.Run("replace", func(t *testing.T) {
		s := strictly(t, api.SudoOnce, mainGo)
		s.disk.folders[key(s.disk.root, "docs")] = []api.FileEntry{file(mainGo)}
		s.rightClick("▯ " + mainGo)
		s.choose("Move")
		s.open("docs/")
		s.click("Move here")
		s.enterSecret(typed)
		s.see("Replace?")
		s.press(enter)
		s.has(mainGo, false)
		s.gone("Password for sudo")
		s.wantQuestions(1)
	})
	t.Run("no trash", func(t *testing.T) {
		s := strictly(t, api.SudoOnce, "docs")
		s.disk.noTrash = map[string]string{"docs": "root has no trash there"}
		s.server.Refuse(api.MethodFilesCount, api.CodeInvalid) // it does not use sudo
		s.click("docs/")
		s.press(delKey)
		s.enterSecret(typed)
		s.see("Delete for good?", "root has no trash there", "What a folder holds goes too.")
		s.has("docs", true)
		s.press(enter)
		s.has("docs", false)
		s.wantQuestions(1)
	})
}

func TestUndoKeepsItsHintWithoutSudo(t *testing.T) {
	s := strictly(t, api.SudoOnce, mainGo)
	s.click("▯ " + mainGo)
	s.press(delKey)
	s.enterSecret(typed)
	s.click("Undo")
	s.see("Password for sudo", "Undo: main.go moved to the trash")
	s.press(esc)
	s.see("Not undone: it was done with sudo", "Undo")
	s.has(mainGo, false)
	s.click("Undo ")
	s.enterSecret(typed)
	s.has(mainGo, true)
	s.see("Undone")
}

// A server that knows nothing of sudo for these methods only says that it cannot.
func TestActionsOnAServerWithoutSudoForThem(t *testing.T) {
	s := strictlyOn(t, sudoOn(t, demo(), 40, api.SudoFiveMinutes, false, proto.CapFilesSudo), "logo.png", mainGo)
	s.old = true
	s.ctrlClick("logo.png")
	s.ctrlClick("▯ " + mainGo)
	s.press(delKey)
	s.see("Not deleted", "main.go: no permission")
	s.press(enter)
	s.renameRow(mainGo, "z.go")
	s.see("Could not do that")
	s.wantQuestions(0)
}

// Another area or connection shares nothing but the frame, and a hidden area asks nothing.
func TestNoQuestionOnceTheListIsLeft(t *testing.T) {
	s := strictly(t, api.SudoFiveMinutes, mainGo)
	s.click("▯ " + mainGo)
	s.send(tea.KeyPressMsg(delKey))
	s.area.Update(ui.AreaHidden{})
	s.settle()
	s.gone("Password for sudo")
	s.has(mainGo, true)
	if s.sudo.open {
		t.Error("sudo is open")
	}
}

const secret = "secret"

// hiding is a list with a folder that only root may read.
func hiding(t *testing.T, keep string, lacks ...string) *strict {
	t.Helper()
	d := demo()
	d.folders[key(d.root, "")] = append(d.folders[key(d.root, "")], dir(secret))
	d.folders[key(d.root, secret)] = []api.FileEntry{file("a.key"), file("b.key")}
	s := strictlyOn(t, sudoOn(t, d, 40, keep, false, lacks...), secret)
	s.hidden[secret] = true
	return s
}

// lists are the requests to list the secret folder with sudo, since the last call.
func (s *strict) lists() (n int) {
	s.t.Helper()
	s.got = nil
	for _, params := range s.sent(api.MethodFilesList) {
		if p := decode[api.FilesList]([]byte(params)); p.Path == secret && p.Sudo {
			n++
		}
	}
	return n
}

func TestListingAFolderOfRoot(t *testing.T) {
	s := hiding(t, api.SudoFiveMinutes)
	s.gone("Use sudo")
	s.open(secret + "/")
	s.refresh()
	s.gone("Password for sudo", "a.key")
	s.see("Use sudo")
	s.snapshot("sudo_folder")
	if n := s.lists(); n != 0 {
		t.Fatalf("listed with sudo %d times without being asked to", n)
	}
	s.click("Use sudo")
	s.see("Password for sudo", "Folder: /work/demo/secret")
	s.press(esc)
	s.gone("a.key")
	s.click("Use sudo")
	s.enterSecret(typed)
	s.see("a.key", "Sudo is open")
	s.gone("Use sudo")

	s.disk.set(func() { s.disk.folders[key(s.disk.root, secret)] = []api.FileEntry{file("c.key")} })
	s.refresh() // which an open sudo is used for
	s.see("c.key")

	s.clock = s.clock.Add(6 * time.Minute)
	s.sudo.open = false
	s.lists()
	s.disk.set(func() { s.disk.folders[key(s.disk.root, secret)] = nil })
	s.refresh()
	s.see("c.key", "Only sudo can read what shows here", "Use sudo")
	s.gone("Password for sudo")
	if n := s.lists(); n != 0 {
		t.Errorf("listed with sudo %d times after its time", n)
	}
	s.wantQuestions(0) // since the last look
}

func TestRefreshingUsesNoSudoThatIsForOneAction(t *testing.T) {
	s := hiding(t, api.SudoOnce)
	s.disk.part = 1 // several answers are one action
	s.open(secret + "/")
	s.click("Use sudo")
	s.enterSecret(typed)
	s.see("a.key", "b.key")
	if n := s.lists(); n != 2 {
		t.Errorf("listed %d times", n)
	}
	s.refresh()
	if n := s.lists(); n != 0 {
		t.Errorf("listed again %d times", n)
	}
	s.click("a.key")
	s.press(delKey)
	s.see("Delete /work/demo/secret/a.key")
	s.enterSecret(typed)
	s.see("a.key moved to the trash", "Only sudo can read what shows here")
	s.click("Use sudo")
	s.enterSecret(typed)
	s.gone("▯ a.key")
}

func TestMovingIntoAFolderOfRoot(t *testing.T) {
	s := hiding(t, api.SudoFiveMinutes)
	s.click("▯ " + mainGo)
	s.more("Move")
	s.open(secret + "/")
	s.see("Password for sudo", "Folder: /work/demo/secret")
	s.enterSecret(typed)
	s.root[mainGo] = true
	s.click("Move here")
	s.gone("Password for sudo")
	s.has(mainGo, false)
}
