package git

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// methods are the names of what was asked of the server since the last call.
func (f *fixture) methods() []string {
	var out []string
	for _, r := range f.server.Requests() {
		out = append(out, r.Method)
	}
	slices.Sort(out)
	return out
}

// entry clicks the action or button with id.
func (f *fixture) entry(id string) {
	f.t.Helper()
	screen := f.screen()
	for _, t := range f.area.targets {
		hit := tui.MouseResult{Item: t.Item}
		got, ok := look.ActionClicked(hit)
		if !ok {
			got, ok = look.Clicked(hit)
		}
		if ok && got == id {
			// the area stands right of the sidebar and below the tab row
			x, y := len([]rune(screen[0]))-f.area.drawn+t.Rect.X+1, t.Rect.Y+2
			f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
			f.settle()
			return
		}
	}
	f.t.Fatalf("no action %q\n%s", id, strings.Join(screen, "\n"))
}

// paneWidth is the width the area was drawn in.
func (f *fixture) paneWidth() int {
	f.screen()
	return f.area.drawn
}

func ahead() *disk {
	d := staged()
	d.upstream, d.ahead, d.behind = "origin/main", 2, 1
	d.job = api.GitJob{Done: true}
	return d
}

func TestEveryActionWithAKeyDoesWhatItsClickDoes(t *testing.T) {
	shown := func(width int, then ...rune) func(t *testing.T) *fixture {
		return func(t *testing.T) *fixture {
			f := opened(t, width, 30, demo())
			for _, r := range then {
				if r == '\r' {
					f.press(enter)
				} else {
					f.press(letter(r))
				}
			}
			return f
		}
	}
	states := map[string]func(t *testing.T) *fixture{
		"changes":        shown(160),
		"changes narrow": shown(80),
		"staged":         func(t *testing.T) *fixture { return opened(t, 160, 30, staged()) },
		"message":        shown(160, 'c'),
		"history":        shown(160, '2'),
		"commit":         shown(160, '2', '\r'),
		"branches":       shown(160, '3'),
		"stashes":        shown(160, '4'),
		"stashes narrow": shown(80, '4'),
	}
	for name, set := range states {
		first := set(t)
		for _, action := range first.area.barActions(first.paneWidth()) {
			if action.Key == "" {
				continue
			}
			t.Run(name+" "+action.Label, func(t *testing.T) {
				pressed, clicked := set(t), set(t)
				pressed.methods()
				clicked.methods()
				pressed.screen() // the program draws before a key arrives
				pressed.press(tea.Key(look.Press(action.Key)))
				clicked.entry(action.ID)
				if a, b := pressed.screen(), clicked.screen(); !slices.Equal(a, b) {
					t.Errorf("key:\n%s\nclick:\n%s", strings.Join(a, "\n"), strings.Join(b, "\n"))
				}
				if a, b := pressed.methods(), clicked.methods(); !slices.Equal(a, b) {
					t.Errorf("the key asked %v, the click %v", a, b)
				}
			})
		}
	}
}

func TestNoViewHasAKeyBar(t *testing.T) {
	for _, width := range []int{160, 80} {
		f := opened(t, width, 30, staged())
		for _, view := range "1234" {
			f.press(letter(view))
			f.gone(" enter Show", " m Actions", " c Commit", " z Stash")
		}
	}
}

func TestPushAndPullAboveTheChanges(t *testing.T) {
	f := opened(t, 160, 30, ahead())
	f.see("↑2 to push ↓1 to pull")
	f.methods()
	f.click("Push ↑2")
	if got := f.methods(); !slices.Contains(got, api.MethodGitPush) {
		t.Errorf("push asked %v", got)
	}
	f.click("Close")
	f.click("Pull ↓1")
	if got := f.methods(); !slices.Contains(got, api.MethodGitPull) {
		t.Errorf("pull asked %v", got)
	}
}

// In little width the actions lose their names, and the menu of More has what one line of signs does not hold.
func TestMoreInLittleWidth(t *testing.T) {
	f := opened(t, 80, 40, ahead())
	f.gone("Branches", "History", "Stashes")
	for _, to := range []string{"Branches", "History", "Stashes"} {
		f.click("⋯")
		f.see("Stage all", "Unstage all", "Amend last commit...", "Pull", "Push", "Find")
		f.click(to)
		f.see("‹ Changes")
		f.click("‹ Changes")
		f.see("⋯")
	}
}

func TestAmendWithoutChanges(t *testing.T) {
	f := opened(t, 120, 30, newDisk())
	f.click(" More ")
	f.click("Amend last commit...")
	f.see("Amend the last commit")
}

// Delete discards only after a question, and never while text is typed.
func TestDeleteDiscardsAfterAsking(t *testing.T) {
	del := tea.Key{Code: tea.KeyDelete}
	for name, ask := range map[string]func(f *fixture){
		"key":   func(f *fixture) { f.press(del) },
		"click": func(f *fixture) { f.click(" Discard ") },
	} {
		t.Run(name, func(t *testing.T) {
			f := opened(t, 160, 30, demo())
			f.click("M docs/guide.md")
			f.methods()
			ask(f)
			f.see("Discard changes?")
			if got := f.methods(); slices.Contains(got, api.MethodGitDiscard) {
				t.Fatalf("discarded without asking: %v", got)
			}
			f.press(enter)
			if got := f.methods(); !slices.Contains(got, api.MethodGitDiscard) {
				t.Errorf("asked %v", got)
			}
		})
	}
}

func TestTypingDoesNothingOfTheActions(t *testing.T) {
	for name, open := range map[string]tea.Key{"message": letter('c'), "find": {Code: 'f', Mod: tea.ModCtrl}} {
		t.Run(name, func(t *testing.T) {
			f := opened(t, 160, 30, staged())
			f.press(open)
			f.methods()
			for _, r := range "c1234rdmsS" {
				f.press(letter(r))
			}
			f.press(tea.Key{Code: tea.KeyDelete})
			f.gone("Discard changes?")
			if got := f.methods(); slices.ContainsFunc(got, func(m string) bool { return m != api.MethodGitStatus && m != api.MethodGitDiff }) {
				t.Errorf("typing asked %v", got)
			}
			c := f.changes()
			text := c.query.String()
			if c.writing != nil {
				text, _ = c.writing.editor.Snapshot()
			}
			if text != "c1234rdmsS" {
				t.Errorf("typed %q", text)
			}
		})
	}
}

func TestFindNarrowsTheChanges(t *testing.T) {
	f := opened(t, 160, 30, demo())
	c := f.changes()
	all := len(c.entries)
	f.press(tea.Key{Code: 'f', Mod: tea.ModCtrl})
	for _, r := range c.entries[0].path {
		f.press(letter(r))
	}
	f.see("┃ ⌕ ")
	if len(c.entries) == 0 || len(c.entries) >= all {
		t.Fatalf("%d of %d entries", len(c.entries), all)
	}
	f.send(tea.PasteMsg{Content: "nothing like it"})
	f.settle()
	f.see("No path matches.")
	f.press(enter, esc)
	f.gone("┃ ⌕ ")
	if len(c.entries) != all {
		t.Errorf("%d of %d entries after esc", len(c.entries), all)
	}
	f.click(" Find ")
	f.see("┃ ⌕ ")
}

func TestCommitButtonsBelow(t *testing.T) {
	for _, key := range []tea.Key{{Code: tea.KeyEnter, Mod: tea.ModCtrl}, {Code: 's', Mod: tea.ModCtrl}, {}} {
		f := opened(t, 120, 30, staged())
		f.press(letter('c'))
		f.press(letter('x'))
		f.methods()
		if key.Code == 0 {
			f.entry(buttonSubmit)
		} else {
			f.press(key)
		}
		if got := f.methods(); !slices.Contains(got, api.MethodGitCommitCreate) {
			t.Errorf("%v asked %v", key, got)
		}
	}
	f := opened(t, 120, 30, staged())
	f.press(letter('c'))
	f.press(letter('x'))
	screen := f.screen()
	x, y := f.find("Cancel   Commit")
	// The area ends above the last row of the screen, one blank right of the buttons.
	if y != len(screen)-2 || x+len("Cancel   Commit ") != len([]rune(screen[y])) {
		t.Errorf("the buttons are not at the lower right:\n%s", strings.Join(screen, "\n"))
	}
	f.entry(buttonCancel)
	f.gone("Commit message")
	f.press(letter('c'))
	f.entry(buttonDrop)
	f.see("Discard message?")
}

func TestWayBackInTheHead(t *testing.T) {
	d := demo()
	d.commits = 3
	f := opened(t, 80, 30, d)
	f.press(enter)
	f.click("‹ Changes")
	f.gone("‹ Changes")
	f.press(letter('2'))
	f.press(enter)
	f.press(enter)
	f.click("‹ Commit")
	f.click("‹ History")
	f.click("‹ Changes")
	if _, ok := f.area.current().(*changes); !ok {
		t.Errorf("shown is %T", f.area.current())
	}
	for _, view := range "234" {
		f.press(letter(view), esc)
		if _, ok := f.area.current().(*changes); !ok {
			t.Errorf("esc in view %c shows %T", view, f.area.current())
		}
	}
}

func TestActionsOfBranchesAndStashesByWidth(t *testing.T) {
	d := branched()
	d.stashes = []api.GitStash{{Ref: "stash@{0}", Message: "for later"}}
	f := opened(t, 160, 30, d)
	f.press(letter('3'))
	f.see("‹ Changes", "◷ Show history   + New branch   ◛ Fetch   ⇣ Pull")
	f.rule()
	f.press(letter('4'))
	f.see("‹ Changes", "▤ Stash changes   ▤ With new files   ✓ Apply   ⇧ Pop   ⌫ Drop")
	f.rule()
	f = opened(t, 80, 30, d)
	f.press(letter('3'))
	f.see("‹ Changes", "⋯")
	f.rule()
	f.click("⋯")
	f.see("History of this branch", "New branch...", "Fetch")
	f.press(esc)
	f.press(letter('4'))
	f.see("▤ Stash changes   ▤ With new files   ✓   ⇧   ⌫   ⋯")
	f.click("⋯")
	f.see("Stash changes and new files...", "Drop...")
}

// A click into the framed find field puts the cursor there.
func TestClickInTheFindBox(t *testing.T) {
	f := opened(t, 160, 30, demo())
	c := f.changes()
	f.press(tea.Key{Code: 'f', Mod: tea.ModCtrl})
	for _, r := range "main" {
		f.press(letter(r))
	}
	x, y := f.find("⌕ main")
	at := tea.Mouse{Button: tea.MouseLeft, X: x + len("ma") + 2, Y: y}
	f.model.Update(tea.MouseClickMsg(at))
	f.send(tea.MouseReleaseMsg(at))
	f.press(letter('!'))
	if got := c.query.String(); got != "ma!in" {
		t.Errorf("the field holds %q", got)
	}
}
