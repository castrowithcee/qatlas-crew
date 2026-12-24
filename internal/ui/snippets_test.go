package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
// open yet. content "" leaves the file missing.
func snipping(t *testing.T, width, height int, content string, set ...func(*Sidebar)) (*fixture, string, state.ID) {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".qatlas", "snippets.yaml")
	if content != "" {
		writeSnippets(t, path, content)
	}
	side := &Sidebar{Narrow: func() int { return 0 }, SnippetsFile: path}
	for _, s := range set {
		s(side)
	}
	f := startSide(t, width, height, side, onePane)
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
			out = append(out, strings.TrimPrefix(r.id, snippetID))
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
		"key":         func(f *fixture, _ state.ID) { f.press("ctrl+b", "&") },
		"status line": func(f *fixture, _ state.ID) { f.on("status:snippets") },
		"menu":        func(f *fixture, _ state.ID) { f.on("menu"); f.choose("Snippets") },
		"pane menu":   func(f *fixture, id state.ID) { f.rightClick("pane:" + string(id)); f.choose("Snippets") },
		"key bar": func(f *fixture, _ state.ID) {
			f.on("status:keys")
			_, buttons := f.model.keyBarLayout()
			i := slices.IndexFunc(buttons, func(b barButton) bool { return b.action == "snippets" })
			f.on("keys:" + strconv.Itoa(i))
		},
	}
	for name, open := range ways {
		t.Run(name, func(t *testing.T) {
			f, _, id := snipping(t, wide, 30, someSnippets)
			open(f, id)
			if got := f.snippetNames(); !slices.Equal(got, []string{"disk", "follow log", "restart", "copy files"}) {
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
	if got := f.snippetNames(); !slices.Equal(got, []string{"list"}) {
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
	f.wantSent(pasted(t, id, "journalctl -fu 'a'\\''b\n[201~c\n'"))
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
	f.on("row:n:follow log")
	f.wantSent()
	if f.goList().chosen != "n:follow log" {
		t.Errorf("chosen %q", f.goList().chosen)
	}
	f.on("row:n:disk")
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

	f.program(id, "cmd.exe")
	f.searchSnippets("follow")
	f.press("enter")
	f.send(tea.PasteMsg{Content: "a & b"})
	f.press("enter")
	f.wantSent()

	f.program(id, "fish")
	f.searchSnippets("follow")
	f.press("enter")
	f.send(tea.PasteMsg{Content: `a\`})
	f.press("enter")
	f.wantSent()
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

func loaded(t *testing.T, path string) []snippets.Snippet {
	t.Helper()
	file, err := snippets.New(path)
	if err != nil {
		t.Fatal(err)
	}
	all, _, err := file.Load()
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSnippetNewInAMissingFile(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, "")
	f.press("ctrl+b", "&")
	f.says("No snippets yet.")
	f.clickText("New")
	f.press("enter")
	f.says("needs a name and a text")
	f.send(tea.PasteMsg{Content: "greet"})
	f.press("tab")
	f.send(tea.PasteMsg{Content: "echo {{who}}"})
	f.press("tab")
	f.send(tea.PasteMsg{Content: "a, b c ,"})
	f.press("enter")
	want := snippets.Snippet{Name: "greet", Command: "echo {{who}}", Tags: []string{"a", "b c"}}
	if got := loaded(t, path); len(got) != 1 || got[0].Name != want.Name || got[0].Command != want.Command ||
		!slices.Equal(got[0].Tags, want.Tags) {
		t.Errorf("saved %+v", got)
	}
	if f.goList().chosen != "n:greet" {
		t.Errorf("chosen %q", f.goList().chosen)
	}
}

func TestSnippetEditAndDeleteKeepTheRest(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, someSnippets)
	f.searchSnippets("follow")
	f.clickText("Edit")
	f.press("tab")
	f.send(tea.PasteMsg{Content: " -n 5"})
	f.press("enter")
	got := content(t, path)
	for _, want := range []string{"# mine", "note: mine # unknown keys stay", "journalctl -fu {{service}} -n 5", "confirm: true"} {
		if !strings.Contains(got, want) {
			t.Errorf("file lacks %q:\n%s", want, got)
		}
	}

	f.clickText("Delete")
	f.says("It is gone in Qatlas Files too.")
	f.press("esc")
	f.goList()
	f.clickText("Delete")
	f.press("enter")
	if got := loaded(t, path); len(got) != 4 || !strings.Contains(content(t, path), "# mine") {
		t.Errorf("after delete %+v", got)
	}
}

func TestSnippetsChangedMeanwhile(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, someSnippets)
	f.searchSnippets("disk")
	f.clickText("Edit")
	f.press("tab")
	f.send(tea.PasteMsg{Content: " /"})
	writeSnippets(t, path, someSnippets+"  - name: other\n    command: uptime\n")
	f.press("enter")
	f.says("changed meanwhile")
	if strings.Contains(content(t, path), "df -h /") {
		t.Error("written over the change")
	}
	f.press("enter")
	if got := content(t, path); !strings.Contains(got, "df -h /") || !strings.Contains(got, "name: other") {
		t.Errorf("file:\n%s", got)
	}

	f.clickText("Delete")
	writeSnippets(t, path, someSnippets)
	f.press("enter")
	f.says("Nothing deleted")
	f.press("esc")
	if content(t, path) != someSnippets {
		t.Error("written over the change")
	}
}

func TestSnippetsBadFileIsNeverWritten(t *testing.T) {
	for name, c := range map[string]struct{ file, says string }{
		"damaged": {"snippets: [\n", "snippets.yaml"},
		"newer":   {"version: 9\nsnippets: []\n", "newer than"},
	} {
		t.Run(name, func(t *testing.T) {
			f, path, _ := snipping(t, wide, 30, c.file)
			f.press("ctrl+b", "&")
			// The path in the reason may wrap anywhere.
			var reason strings.Builder
			for _, r := range f.goList().layout(f.model).rows {
				for _, s := range r.spans {
					reason.WriteString(strings.ReplaceAll(s.text, " ", ""))
				}
			}
			if !strings.Contains(reason.String(), strings.ReplaceAll(c.says, " ", "")) {
				t.Errorf("reason %q", reason.String())
			}
			if got := len(f.goList().buttons); got != 0 {
				t.Errorf("%d buttons", got)
			}
			f.press("enter")
			if content(t, path) != c.file {
				t.Error("the file was written")
			}
		})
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
}
