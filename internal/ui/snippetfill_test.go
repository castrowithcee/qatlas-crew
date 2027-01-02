package ui

import (
	"io/fs"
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

const releaseInstall = `name: release install
text: |-
  curl -fsSL https://example.com/{{project}}/v{{version}}/install.sh |
    sh -s -- v{{version}} --dir {{dir}} --channel {{channel}}
variables:
  project:
    comment: Name of the repository
    default: shop-api
    choices: [shop-api, docs-site, mailcheck]
  version:
    comment: Without the v, for example 0.3.0
  dir:
    comment: Where the program goes
    default: ~/.local/bin
  channel:
    default: stable
    choices: [stable, beta]
`

// filling has a snippet of the own source open on the page of its values.
func filling(t *testing.T, width, height int, id, file string, set ...func(*Sidebar)) (*fixture, string, state.ID) {
	t.Helper()
	f, path, pane := snipping(t, width, height, "", set...)
	writeSnippets(t, snippetFile(path, id), file)
	f.useFromList(id, "enter")
	return f, path, pane
}

// useFromList opens the list and presses key on the snippet id.
func (f *fixture) useFromList(id, key string) {
	f.t.Helper()
	f.press("ctrl+b", "&")
	f.clock.advance(2 * DoubleClickWindow)
	f.on("row:n:mine/" + id)
	f.press(key)
}

func (f *fixture) values() *snippetFill {
	f.t.Helper()
	s, ok := f.model.pop.(*snippetFill)
	if !ok {
		f.t.Fatalf("no page of values is open: %T", f.model.pop)
	}
	return s
}

// shownLine is the preview as one string.
func (f *fixture) shownLine() (out string) {
	f.t.Helper()
	s := f.values()
	for i, r := range s.layout(f.model).rows {
		if i > 0 {
			out += r.sep
		}
		out += r.text
	}
	return out
}

// replace gives the field with the keyboard a new value.
func (f *fixture) replace(text string) {
	f.t.Helper()
	f.press("ctrl+a")
	f.put(text)
}

func (f *fixture) clickFill(part string) {
	f.t.Helper()
	f.clock.advance(2 * DoubleClickWindow)
	f.on("fill:" + part)
	f.settle()
}

func TestSnippetPreviewIsTheLine(t *testing.T) {
	values := map[string]string{"a": `it's "x" $y`, "b": "two\nlines\n"}
	for name, sn := range map[string]snippets.Snippet{
		"sh":         {Command: "echo {{a}} {{b}} {{a}}"},
		"powershell": {Command: "Write-Output {{a}} {{b}}", Shell: snippets.ShellPowerShell},
		"text":       {Command: "Don't say \"{{a}}\"\n\\{{a}} {{b}}\n", Kind: snippets.KindText},
	} {
		t.Run(name, func(t *testing.T) {
			want, err := snippetLine(sn, snippets.Values{Named: values})
			if err != nil {
				t.Fatal(err)
			}
			parts, err := snippetPreview(snippetUse{sn: sn}, []string{"a", "b"}, values)
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			for _, p := range parts {
				got += p.text
			}
			if got != want {
				t.Errorf("shown %q, inserted %q", got, want)
			}
		})
	}
}

func TestSnippetPreviewMarksWhatIsEmpty(t *testing.T) {
	sn := snippets.Snippet{Command: "cp {{from}} {{to}}"}
	parts, err := snippetPreview(snippetUse{sn: sn}, []string{"from", "to"}, map[string]string{"from": "a b", "to": ""})
	if err != nil {
		t.Fatal(err)
	}
	var empty, filled []string
	for _, p := range parts {
		switch {
		case p.empty:
			empty = append(empty, p.text)
		case p.name != "":
			filled = append(filled, p.text)
		}
	}
	if !slices.Equal(empty, []string{"{{to}}"}) || !slices.Equal(filled, []string{"'a b'"}) {
		t.Errorf("empty %q, filled %q", empty, filled)
	}
}

func TestSnippetValuesChangeInAnyOrder(t *testing.T) {
	f, _, pane := filling(t, wide, 40, "release", releaseInstall)
	for _, want := range []string{"Name of the repository", "Without the v", "{{version}}", "'shop-api'", "Cancel", "Run", "Insert"} {
		f.says(want)
	}
	f.clickFill("choice:project:1")
	f.clickFill("var:version")
	f.put("1.0")
	f.clickFill("var:channel")
	f.replace("nightly") // none of the choices
	f.clickFill("var:version")
	f.replace("2.0")
	f.press("shift+tab", "shift+tab", "shift+tab", "shift+tab")
	if got := f.values().focus; got != "var:project" {
		t.Fatalf("focus %q", got)
	}
	f.replace("mine")
	want := "curl -fsSL https://example.com/'mine'/v$'2\\0560'/install.sh |\n" +
		"  sh -s -- v$'2\\0560' --dir $'\\176\\057\\056local\\057bin' --channel 'nightly'"
	if got := f.shownLine(); got != want {
		t.Errorf("shown %q", got)
	}
	f.clickFill(partInsert)
	f.wantSent(pasted(t, pane, want))
}

func TestSnippetValuesEnterAndRun(t *testing.T) {
	file := "name: go\ntext: run {{a}} {{b}}\n"
	f, _, pane := filling(t, wide, 30, "go", file)
	f.put("1")
	f.press("enter")
	if got := f.values().focus; got != "var:b" {
		t.Fatalf("focus %q", got)
	}
	f.put("2")
	f.press("enter") // from the last field
	f.wantSent(pasted(t, pane, "run '1' '2'"))

	f.useFromList("go", "enter")
	if got := f.shownLine(); got != "run {{a}} {{b}}" {
		t.Errorf("the values are back: %q", got)
	}
	f.press("ctrl+enter")
	f.wantSent(pasted(t, pane, "run '' ''"), entered(t, pane))

	f.useFromList("go", "ctrl+enter")
	f.press("enter", "enter")
	f.wantSent(pasted(t, pane, "run '' ''"), entered(t, pane))

	f.useFromList("go", "enter")
	f.clickFill(partRun)
	f.wantSent(pasted(t, pane, "run '' ''"), entered(t, pane))

	f.useFromList("go", "enter")
	f.clickFill(partCancel)
	f.goList()
	f.wantSent()
}

func TestSnippetValuesWithoutRun(t *testing.T) {
	f, _, _ := filling(t, wide, 30, "go", "name: go\ntext: run {{a}}\n",
		func(s *Sidebar) { s.SnippetRun = func() bool { return false } })
	if f.has("fill:" + partRun) {
		t.Error("Run is offered")
	}
	f.press("ctrl+enter")
	f.wantSent()
	f.values()
}

func TestSnippetValuesWithQuotes(t *testing.T) {
	value := `a'b "c"`
	f, _, pane := filling(t, wide, 30, "sh", "name: sh\ntext: echo {{v}}\n")
	f.put(value)
	f.press("enter")
	f.wantSent(pasted(t, pane, `echo 'a'\''b "c"'`))

	f.program(pane, "pwsh.exe")
	writeSnippets(t, snippetFile(f.model.side.SnippetsDir+".yaml", "ps"),
		"name: ps\nshell: powershell\ntext: Write-Output {{v}}\n")
	f.useFromList("ps", "enter")
	f.put(value)
	want := `Write-Output 'a''b "c"'`
	if got := f.shownLine(); got != want {
		t.Errorf("shown %q", got)
	}
	f.press("enter")
	f.wantSent(pasted(t, pane, want))
}

func TestSnippetTextIntoThePrompt(t *testing.T) {
	f, path, pane := snipping(t, wide, 30, "")
	writeSnippets(t, snippetFile(path, "say"), "name: say\nkind: text\ntext: Don't change {{b}}\n")
	f.server.Describe(api.Pane{ID: pane, Status: api.StatusRunning, Agent: promptAgent, Program: "bash"})
	f.settle()
	editor, err := newPromptEditor("")
	if err != nil {
		t.Fatal(err)
	}
	f.model.addPrompt(pane).editor = editor
	f.actions("say")
	f.press("enter")
	if f.has("fill:" + partRun) {
		t.Error("Run is offered for a prompt")
	}
	f.put(`the "main" file`)
	f.press("ctrl+enter")
	f.values()
	f.press("enter")
	if got, want := f.promptText(), `Don't change the "main" file`; got != want {
		t.Errorf("the prompt is %q", got)
	}
	f.wantSent()
}

func TestSnippetMoreValuesThanRoom(t *testing.T) {
	var text []string
	for _, name := range strings.Fields("a b c d e f g h i j k l") {
		text = append(text, "--"+name+" {{"+name+"}}")
	}
	file := "name: many\ntext: |-\n  run\n  " + strings.Join(text, "\n  ") + "\n"
	for _, width := range []int{wide, 40} {
		f, _, pane := filling(t, width, 18, "many", file, func(s *Sidebar) { s.Narrow = nil })
		if f.has("fill:var:l") {
			t.Fatal("all fields fit")
		}
		for range 11 {
			f.press("enter")
		}
		if !f.has("fill:var:l") || f.has("fill:var:a") {
			t.Errorf("%d: the page does not scroll to the last field", width)
		}
		f.put("z")
		if !strings.Contains(f.screen(), "--l 'z'") {
			t.Errorf("%d: the preview does not follow:\n%s", width, f.screen())
		}
		f.snapshot(map[int]string{wide: "snippet_values_many", 40: "snippet_values_many_narrow"}[width])
		f.wheelsBothApart(width)
		f.clickFill(partInsert)
		if got := f.intoPane(); len(got) != 1 || !strings.Contains(got[0], `--l 'z'`) || got[0] == pasted(t, pane, "") {
			t.Errorf("%d: sent %q", width, got)
		}
	}
}

// wheelsBothApart turns the wheel over the preview, then over the fields.
func (f *fixture) wheelsBothApart(width int) {
	f.t.Helper()
	// The wheel moves the preview and the fields, each on its own.
	x, y := f.find("fill:" + partPreview)
	top := f.values().top
	up := func() {
		for range 20 {
			f.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: x, Y: y})
		}
	}
	up()
	// The preview goes first, and at its end the fields go on.
	if f.values().ptop != 0 || f.values().top != 0 || top == 0 {
		f.t.Errorf("%d: preview at %d, fields at %d", width, f.values().ptop, f.values().top)
	}
	if f.values().top != 0 || !f.has("fill:var:a") {
		f.t.Errorf("%d: fields at %d", width, f.values().top)
	}
}

func TestSnippetPaneClosedWhileFilling(t *testing.T) {
	f, _, pane := filling(t, wide, 30, "go", "name: go\nkind: text\ntext: hi {{a}}\n")
	f.server.Change(func(s *state.Session) {
		_, _ = s.SplitPane(pane, state.Right, 0.5)
		_ = s.ClosePane(pane)
	})
	f.settle()
	f.put("x")
	f.press("enter")
	f.wantSent()
	f.says("The pane has ended")
}

func TestSnippetValuesAreNotKept(t *testing.T) {
	typed := secret()
	f, path, _ := filling(t, wide, 30, "login", "name: login\ntext: login {{token}}\n")
	f.put(typed)
	f.press("enter")
	root := filepath.Dir(filepath.Dir(path))
	err := filepath.WalkDir(root, func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(at)
		if strings.Contains(string(b), typed) {
			t.Errorf("the value is in %s", at)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSnippetPreviewIsSelected(t *testing.T) {
	f, _, _ := filling(t, wide, 30, "go", "name: go\nkind: text\ntext: hello there\n  {{a}}\n")
	x, y := f.find("fill:" + partPreview)
	f.drag(x+1, y, [2]int{x + 5, y})
	if !slices.Equal(f.local, []string{"hello"}) {
		t.Errorf("copied %q", f.local)
	}
}

func TestSnippetValueScreens(t *testing.T) {
	for name, width := range map[string]int{"snippet_values": wide, "snippet_values_narrow": 40} {
		f, _, _ := filling(t, width, 30, "release", releaseInstall, func(s *Sidebar) { s.Narrow = nil })
		f.snapshot(name)
	}
}
