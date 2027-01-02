package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const someSnippets = `# mine
version: 1
snippets:
  - name: disk
    command: df -h
    tags: [ops]
  - name: follow log
    command: journalctl -fu {{service}}
    note: mine # unknown keys stay
  - name: restart
    command: systemctl restart {{service}}
    confirm: true
  - name: copy files
    command: cp {} {{target}}
  - name: list
    command: Get-ChildItem {{path}}
    shell: powershell
`

// snipping is the user interface with a collection of its own, and no window
// open yet. content is the single file that is taken over, "" for none. The
// path returned is that file.
func snipping(t *testing.T, width, height int, content string, set ...func(*Sidebar)) (*fixture, string, state.ID) {
	t.Helper()
	return snippingOn(t, "", width, height, content, set...)
}

// snippingOn is snipping with a server that names its operating system.
func snippingOn(t *testing.T, os string, width, height int, content string, set ...func(*Sidebar)) (*fixture, string, state.ID) {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".qatlas", "snippets.yaml")
	if content != "" {
		writeSnippets(t, path, content)
	}
	side := &Sidebar{Narrow: func() int { return 0 }, SnippetsDir: strings.TrimSuffix(path, ".yaml")}
	for _, s := range set {
		s(side)
	}
	f := startOn(t, os, width, height, side, onePane)
	id := f.client.Focused()
	f.program(id, "bash")
	return f, path, id
}

func writeSnippets(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) program(id state.ID, name string) {
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Dir: "/work", Program: name})
	f.settle()
	f.requests()
}

func (f *fixture) snippetNames() (out []string) {
	f.t.Helper()
	for _, r := range f.goList().layout(f.model).rows {
		if r.id != "" && !r.tail {
			out = append(out, strings.TrimPrefix(r.id, snippetID+ownSource+"/"))
		}
	}
	return out
}

// sent are the requests that put something into a pane.
func (f *fixture) intoPane() (out []string) {
	f.t.Helper()
	for _, r := range f.requests() {
		if strings.HasPrefix(r, api.MethodPanePaste+" ") || strings.HasPrefix(r, api.MethodPaneKey+" ") {
			out = append(out, r)
		}
	}
	return out
}

func pasted(t *testing.T, id state.ID, text string) string {
	t.Helper()
	b, err := json.Marshal(api.PanePaste{Pane: id, Text: text, NeedBracketed: true})
	if err != nil {
		t.Fatal(err)
	}
	return api.MethodPanePaste + " " + string(b)
}

func entered(t *testing.T, id state.ID) string {
	t.Helper()
	b, err := json.Marshal(api.PaneKey{Pane: id, Key: api.Key{Code: api.KeyEnter}})
	if err != nil {
		t.Fatal(err)
	}
	return api.MethodPaneKey + " " + string(b)
}

func (f *fixture) wantSent(want ...string) {
	f.t.Helper()
	if got := f.intoPane(); !slices.Equal(got, want) {
		f.t.Errorf("sent %q, want %q", got, want)
	}
}

func (f *fixture) searchSnippets(name string) {
	f.t.Helper()
	f.press("ctrl+b", "&")
	f.send(tea.PasteMsg{Content: name})
}

func (f *fixture) says(text string) {
	f.t.Helper()
	if !strings.Contains(f.screen(), text) {
		f.t.Errorf("screen does not say %q:\n%s", text, f.screen())
	}
}

// clickText taps the button that reads label, in the last line that has it.
func (f *fixture) clickText(label string) {
	f.t.Helper()
	lines := strings.Split(f.screen(), "\n")
	for y := len(lines) - 1; y >= 0; y-- {
		if at := strings.LastIndex(lines[y], label); at >= 0 {
			f.tap(f.model.method.StringWidth(lines[y][:at]), y)
			f.settle()
			return
		}
	}
	f.t.Fatalf("nothing reads %q:\n%s", label, f.screen())
}

func TestSnippetsByEveryWay(t *testing.T) {
	ways := map[string]func(f *fixture, id state.ID){
		"key":       func(f *fixture, _ state.ID) { f.press("ctrl+b", "&") },
		"menu":      func(f *fixture, _ state.ID) { f.on("menu"); f.choose("Snippets") },
		"pane menu": func(f *fixture, id state.ID) { f.rightClick("pane:" + string(id)); f.choose("Snippets") },
		"actions": func(f *fixture, _ state.ID) {
			f.on("actions")
			f.send(tea.PasteMsg{Content: "insert, run and manage"})
			f.press("enter")
		},
	}
	for name, open := range ways {
		t.Run(name, func(t *testing.T) {
			f, _, id := snipping(t, wide, 30, someSnippets)
			open(f, id)
			if got := f.snippetNames(); !slices.Equal(got, []string{"copy-files", "disk", "follow-log", "restart"}) {
				t.Errorf("listed %q", got)
			}
		})
	}
}

func TestSnippetsSearchAndShell(t *testing.T) {
	f, _, id := snipping(t, wide, 30, someSnippets)
	f.searchSnippets("ops")
	if got := f.snippetNames(); !slices.Equal(got, []string{"disk"}) {
		t.Errorf("by tag: %q", got)
	}
	f.press("esc")
	f.program(id, "pwsh.exe")
	f.press("ctrl+b", "&")
	want := []string{"copy-files", "disk", "follow-log", "list", "restart"}
	if got := f.snippetNames(); !slices.Equal(got, want) {
		t.Errorf("in PowerShell: %q", got)
	}
}

func TestSnippetInsertNeverSends(t *testing.T) {
	f, _, id := snipping(t, wide, 30, someSnippets)
	f.searchSnippets("disk")
	f.press("enter")
	f.wantSent(pasted(t, id, "df -h"))
	if f.model.pop != nil {
		t.Error("the window stayed open")
	}

	f.searchSnippets("follow")
	f.press("enter")
	f.send(tea.PasteMsg{Content: "a'b\r\n\x1b[201~c\x03\n"})
	f.press("enter")
	f.wantSent(pasted(t, id, `journalctl -fu $'a\047b\012\133201\176c\012'`))
}

func TestSnippetRunSendsOnce(t *testing.T) {
	f, _, id := snipping(t, wide, 30, someSnippets)
	f.searchSnippets("disk")
	f.press("ctrl+enter")
	f.wantSent(pasted(t, id, "df -h"), entered(t, id))

	// confirm: asked for before a run, not before an insert.
	f.searchSnippets("restart")
	f.press("ctrl+enter")
	f.send(tea.PasteMsg{Content: "web"})
	f.press("enter")
	f.wantSent()
	f.says("systemctl restart 'web'")
	f.press("esc")
	f.wantSent()

	f.searchSnippets("restart")
	f.press("ctrl+enter")
	f.send(tea.PasteMsg{Content: "web"})
	f.press("enter", "enter")
	f.wantSent(pasted(t, id, "systemctl restart 'web'"), entered(t, id))

	f.searchSnippets("restart")
	f.press("enter")
	f.send(tea.PasteMsg{Content: "web"})
	f.press("enter")
	f.wantSent(pasted(t, id, "systemctl restart 'web'"))
}

func TestSnippetClickOnlyChooses(t *testing.T) {
	f, _, id := snipping(t, wide, 30, someSnippets)
	f.press("ctrl+b", "&")
	f.on("row:n:mine/follow-log")
	f.wantSent()
	if f.goList().chosen != "n:mine/follow-log" {
		t.Errorf("chosen %q", f.goList().chosen)
	}
	f.on("row:n:mine/disk")
	f.clickText("Run")
	f.wantSent(pasted(t, id, "df -h"), entered(t, id))
}

func TestSnippetRunSwitchedOff(t *testing.T) {
	f, _, _ := snipping(t, wide, 30, someSnippets, func(s *Sidebar) { s.SnippetRun = func() bool { return false } })
	f.press("ctrl+b", "&")
	if strings.Contains(f.screen(), "Run ") || strings.Contains(f.screen(), "ctrl+enter") {
		t.Errorf("Run is offered:\n%s", f.screen())
	}
	f.press("ctrl+enter")
	f.wantSent()
	f.goList()
}

func TestSnippetRefusals(t *testing.T) {
	f, _, id := snipping(t, wide, 30, someSnippets)
	f.searchSnippets("copy")
	f.press("enter")
	f.wantSent()
	f.says("chosen files")

	// cmd.exe is known to fail before anything is typed.
	f.press("esc")
	f.program(id, "cmd.exe")
	f.searchSnippets("follow")
	f.press("enter")
	f.says("cmd.exe cannot keep")
	f.send(tea.PasteMsg{Content: "a & b"})
	f.press("enter")
	f.wantSent()
	f.values()

	// fish only with a backslash, and the values stay to be changed.
	f.press("esc", "esc")
	f.program(id, "fish")
	f.searchSnippets("follow")
	f.press("enter")
	f.send(tea.PasteMsg{Content: `a\`})
	f.says("with a backslash")
	f.press("enter")
	f.wantSent()
	f.press("backspace", "enter")
	f.wantSent(pasted(t, id, "journalctl -fu 'a'"))

	for _, shell := range []string{"fish", "dash"} {
		f.program(id, shell)
		f.searchSnippets("follow")
		f.press("enter")
		f.send(tea.PasteMsg{Content: "a\nb"})
		f.says("a line break")
		f.press("enter")
		f.wantSent()
		f.press("backspace", "backspace", "enter")
		f.wantSent(pasted(t, id, "journalctl -fu 'a'"))
	}
}

func TestSnippetValuesRefusedByOddShells(t *testing.T) {
	for _, shell := range []string{"nu", "elvish", "xonsh", "csh", "tcsh"} {
		t.Run(shell, func(t *testing.T) {
			f, _, id := snipping(t, wide, 30, someSnippets)
			f.program(id, shell)
			for _, by := range []string{"enter", "ctrl+enter"} {
				f.searchSnippets("follow")
				f.press("enter")
				f.says(shell + " reads quotes")
				f.send(tea.PasteMsg{Content: "a!b"})
				f.press(by)
				f.wantSent()
				f.values()
				f.press("esc", "esc")
			}
			if got, want := f.inserted("disk"), pasted(t, id, "df -h"); got != want {
				t.Errorf("without a value: sent %s, want %s", got, want)
			}
		})
	}
}

func TestSnippetRefusedPasteIsNotRun(t *testing.T) {
	f, _, id := snipping(t, wide, 30, someSnippets)
	f.server.Refuse(api.MethodPanePaste, api.CodeNotRunning)
	f.searchSnippets("disk")
	f.press("ctrl+enter")
	f.wantSent(pasted(t, id, "df -h"))
	f.says("Not inserted")
}

func TestSnippetPaneEnded(t *testing.T) {
	f, _, id := snipping(t, wide, 30, someSnippets)
	f.searchSnippets("follow")
	f.press("ctrl+enter")
	f.server.Change(func(s *state.Session) {
		_, _ = s.SplitPane(id, state.Right, 0.5)
		_ = s.ClosePane(id)
	})
	f.settle()
	f.press("enter")
	f.wantSent()
	f.says("The pane has ended")
}

// own is the own source beside the old file.
func own(t *testing.T, path string) *snippets.Source {
	t.Helper()
	source, err := snippets.NewSource(filepath.Join(strings.TrimSuffix(path, ".yaml"), ownSource))
	if err != nil {
		t.Fatal(err)
	}
	return source
}

func loaded(t *testing.T, path string) []snippets.Stored {
	t.Helper()
	contents, err := own(t, path).Load()
	if err != nil {
		t.Fatal(err)
	}
	return contents.Snippets
}

// snippetFile is the file of the snippet id in the own source.
func snippetFile(path, id string) string {
	return filepath.Join(strings.TrimSuffix(path, ".yaml"), ownSource, snippets.SnippetFolder, id+".yaml")
}

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSnippetNewInAMissingFolder(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, "")
	f.press("ctrl+b", "&")
	f.says("No snippets yet.")
	f.clickText("New")
	f.press("ctrl+s")
	f.says("Give the snippet a name.")
	f.says("Type the command.")
	f.send(tea.PasteMsg{Content: "greet"})
	f.formTo(partText)
	f.send(tea.PasteMsg{Content: "echo {{who}}"})
	f.formTo(partTag)
	f.send(tea.PasteMsg{Content: "a, b c ,"})
	f.press("ctrl+s")
	want := snippets.Snippet{Name: "greet", Command: "echo {{who}}", Tags: []string{"a", "b c"}}
	if got := loaded(t, path); len(got) != 1 || got[0].Name != want.Name || got[0].Command != want.Command ||
		!slices.Equal(got[0].Tags, want.Tags) {
		t.Errorf("saved %+v", got)
	}
	if f.goList().chosen != "n:mine/greet" {
		t.Errorf("chosen %q", f.goList().chosen)
	}
}

func TestSnippetEditAndDeleteKeepTheRest(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, someSnippets)
	f.searchSnippets("follow")
	f.clickText("Edit")
	f.formTo(partText)
	f.send(tea.PasteMsg{Content: " -n 5"})
	f.press("ctrl+s")
	got := content(t, snippetFile(path, "follow-log"))
	for _, want := range []string{"note: mine # unknown keys stay", "journalctl -fu {{service}} -n 5"} {
		if !strings.Contains(got, want) {
			t.Errorf("file lacks %q:\n%s", want, got)
		}
	}

	f.clickText("Delete")
	f.says("Its file in the shared folder is deleted.")
	f.press("esc")
	f.goList()
	f.clickText("Delete")
	f.press("enter")
	// The old file still holds it, but it does not come back.
	if got := loaded(t, path); len(got) != 4 {
		t.Errorf("after delete %+v", got)
	}
	if content(t, path) != someSnippets {
		t.Error("the old file was written")
	}
}

func TestSnippetsChangedMeanwhile(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, someSnippets)
	f.searchSnippets("disk")
	f.clickText("Edit")
	f.formTo(partText)
	f.send(tea.PasteMsg{Content: " /"})
	writeSnippets(t, snippetFile(path, "disk"), "name: disk\ntext: df -h\ntags: [other]\n")
	f.press("ctrl+s")
	f.says("changed meanwhile")
	if strings.Contains(content(t, snippetFile(path, "disk")), "df -h /") {
		t.Error("written over the change")
	}
	f.press("ctrl+s")
	if got := content(t, snippetFile(path, "disk")); !strings.Contains(got, "df -h /") || !strings.Contains(got, "other") {
		t.Errorf("file:\n%s", got)
	}

	f.clickText("Delete")
	writeSnippets(t, snippetFile(path, "disk"), "name: disk\ntext: df\n")
	f.press("enter")
	f.says("Nothing deleted")
	f.press("esc")
	if content(t, snippetFile(path, "disk")) != "name: disk\ntext: df\n" {
		t.Error("written over the change")
	}
}

// reasons is what the window says, without blanks, as a path may wrap anywhere.
func (f *fixture) reasons() string {
	f.t.Helper()
	var out strings.Builder
	for _, r := range f.goList().layout(f.model).rows {
		for _, s := range r.spans {
			out.WriteString(strings.ReplaceAll(s.text, " ", ""))
		}
	}
	return out.String()
}

func TestSnippetsBadOldFileIsNeverWritten(t *testing.T) {
	for name, c := range map[string]struct{ file, says string }{
		"damaged": {"snippets: [\n", "snippets.yaml"},
		"newer":   {"version: 9\nsnippets: []\n", "newer than"},
	} {
		t.Run(name, func(t *testing.T) {
			f, path, _ := snipping(t, wide, 30, c.file)
			writeSnippets(t, snippetFile(path, "up"), "name: up\ntext: uptime\n")
			f.press("ctrl+b", "&")
			if want := strings.ReplaceAll(c.says, " ", ""); !strings.Contains(f.reasons(), want) {
				t.Errorf("reason %q", f.reasons())
			}
			if got := f.snippetNames(); !slices.Equal(got, []string{"up"}) {
				t.Errorf("listed %q", got)
			}
			if content(t, path) != c.file {
				t.Error("the file was written")
			}
		})
	}
}

func TestSnippetsBrokenFileBesideGoodOnes(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, someSnippets)
	writeSnippets(t, snippetFile(path, "broken"), "name: [\n")
	f.press("ctrl+b", "&")
	if !strings.Contains(f.reasons(), "broken.yaml") {
		t.Errorf("reason %q", f.reasons())
	}
	if got := f.snippetNames(); len(got) != 4 {
		t.Errorf("listed %q", got)
	}
}

func TestSnippetsNewerSourceIsNeverWritten(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, "")
	head := filepath.Join(strings.TrimSuffix(path, ".yaml"), ownSource, snippets.SourceFile)
	writeSnippets(t, head, "version: 9\n")
	f.press("ctrl+b", "&")
	if !strings.Contains(f.reasons(), "newerthan") {
		t.Errorf("reason %q", f.reasons())
	}
	if got := len(f.goList().buttons); got != 0 {
		t.Errorf("%d buttons", got)
	}
}

func TestSnippetsTakenOverFromTheOldFile(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, someSnippets)
	f.press("ctrl+b", "&")
	if got := f.snippetNames(); len(got) != 4 {
		t.Errorf("listed %q", got)
	}
	if content(t, path) != someSnippets {
		t.Error("the old file was written")
	}
	// An older program adds to the old file later on.
	later := someSnippets + "  - name: uptime\n    command: uptime\n"
	writeSnippets(t, path, later)
	f.press("esc", "ctrl+b", "&")
	if got := f.snippetNames(); !slices.Contains(got, "uptime") || len(got) != 5 {
		t.Errorf("listed %q", got)
	}
	if content(t, path) != later {
		t.Error("the old file was written")
	}
}

func TestSnippetsWithTheSameName(t *testing.T) {
	f, path, id := snipping(t, wide, 30, "")
	writeSnippets(t, snippetFile(path, "go"), "name: go\ntext: first\n")
	writeSnippets(t, snippetFile(path, "go-2"), "name: go\ntext: second\n")
	f.press("ctrl+b", "&")
	if got := f.snippetNames(); !slices.Equal(got, []string{"go", "go-2"}) {
		t.Errorf("listed %q", got)
	}
	f.on("row:n:mine/go-2")
	f.press("enter")
	f.wantSent(pasted(t, id, "second"))
}

func TestSnippetsOfSeveralLines(t *testing.T) {
	f, path, id := snipping(t, wide, 30, "")
	writeSnippets(t, snippetFile(path, "two"), "name: two\ntext: |\n  cd {{dir}}\n  ls\n")
	writeSnippets(t, snippetFile(path, "say"), "name: say\nkind: text\ntext: |\n  Don't change {{what}}\n  please\n")
	f.searchSnippets("two")
	f.press("ctrl+enter")
	f.send(tea.PasteMsg{Content: "/tmp"})
	f.press("enter")
	f.wantSent(pasted(t, id, "cd $'\\057tmp'\nls"), entered(t, id))

	f.searchSnippets("say")
	f.press("enter")
	f.send(tea.PasteMsg{Content: "a'b"})
	f.press("enter")
	f.wantSent(pasted(t, id, "Don't change a'b\nplease"))

	// Saving the form keeps the lines.
	f.searchSnippets("two")
	f.clickText("Edit")
	f.formTo(partText)
	f.press("enter")
	f.send(tea.PasteMsg{Content: "pwd"})
	f.press("ctrl+s")
	if got := loaded(t, path); got[1].Command != "cd {{dir}}\nls\npwd" {
		t.Errorf("saved %q", got[1].Command)
	}
}

// The kit quotes a value in a command of several lines in a way that fish and dash do not read, unless it is a name.
func TestSnippetsOfSeveralLinesInOtherShells(t *testing.T) {
	for _, shell := range []string{"fish", "dash"} {
		t.Run(shell, func(t *testing.T) {
			f, path, id := snipping(t, wide, 30, "")
			writeSnippets(t, snippetFile(path, "two"), "name: two\ntext: |\n  cd {{dir}}\n  ls\n")
			f.program(id, shell)
			f.searchSnippets("two")
			f.press("enter")
			f.put("a/b")
			f.says("that this value needs")
			f.press("enter")
			f.wantSent()
			f.press("backspace", "backspace", "enter")
			f.wantSent(pasted(t, id, "cd 'a'\nls"))
		})
	}
}

func TestSnippetValuesForSh(t *testing.T) {
	values := map[string]string{"value dir": "/tmp"}
	for system, refused := range map[string]bool{"": true, snippets.OSLinux: true, snippets.OSMacOS: false, snippets.OSWindows: false} {
		u := snippetUse{system: system, sn: snippets.Snippet{Command: "cd {{dir}}\nls"}}
		if why := u.valueProblem("sh", values); (why != "") != refused {
			t.Errorf("several lines on %q: %q", system, why)
		}
		u.sn.Command = "cd {{dir}}"
		if why := u.valueProblem("sh", values); why != "" {
			t.Errorf("one line on %q: %q", system, why)
		}
	}
}

func TestSnippetsCleanNames(t *testing.T) {
	f, _, _ := snipping(t, wide, 30, "snippets:\n  - name: \"a\\u202eb\"\n    command: echo\n")
	f.press("ctrl+b", "&")
	if strings.ContainsRune(f.screen(), '\u202e') {
		t.Error("a direction mark reached the screen")
	}
}

func TestSnippetScreens(t *testing.T) {
	f, _, _ := snipping(t, wide, 24, someSnippets)
	f.press("ctrl+b", "&")
	f.snapshot("snippets")
	f.clickText("Edit")
	f.snapshot("snippets_edit")

	n, _, _ := snipping(t, 40, 20, someSnippets, func(s *Sidebar) { s.Narrow = nil })
	n.press("ctrl+b", "&")
	n.snapshot("snippets_narrow")
	n.clickText("Edit")
	n.snapshot("snippets_edit_narrow")
}
