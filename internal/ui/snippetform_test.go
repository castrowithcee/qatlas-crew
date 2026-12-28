package ui

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

func (f *fixture) form() *snippetForm {
	f.t.Helper()
	form, ok := f.model.pop.(*snippetForm)
	if !ok {
		f.t.Fatalf("no form is open: %T", f.model.pop)
	}
	return form
}

// formTo gives a part of the form the keyboard, with the keyboard alone.
func (f *fixture) formTo(key string) {
	f.t.Helper()
	for range 80 {
		if f.form().focus == key {
			return
		}
		f.press("tab")
	}
	f.t.Fatalf("tab never reaches %q: %q", key, f.form().order(f.model))
}

// pressPart presses the button of the form that has the key.
func (f *fixture) pressPart(key string) {
	f.t.Helper()
	f.formTo(key)
	f.press("enter")
}

// clickPart clicks a part of the form.
func (f *fixture) clickPart(key string) {
	f.t.Helper()
	f.model.View()
	f.clock.advance(2 * DoubleClickWindow)
	f.on("form:" + key)
	f.settle()
}

func (f *fixture) put(text string) {
	f.t.Helper()
	f.send(tea.PasteMsg{Content: text})
}

func saved(t *testing.T, path, id string) snippets.Snippet {
	t.Helper()
	for _, s := range loaded(t, path) {
		if s.ID == id {
			return s.Snippet
		}
	}
	t.Fatalf("no snippet %q", id)
	return snippets.Snippet{}
}

func newSnippet(t *testing.T, width, height int) (*fixture, string) {
	t.Helper()
	f, path, _ := snipping(t, width, height, someSnippets)
	f.press("ctrl+b", "&")
	f.clickText("New")
	return f, path
}

func TestSnippetFormByKeyboard(t *testing.T) {
	f, path := newSnippet(t, wide, 24)
	f.put("deploy")
	f.pressPart("kind:text")
	f.pressPart("kind:command")
	f.formTo(partText)
	f.put("ship {{app}}")
	f.press("enter")
	f.put("echo done")
	f.formTo("var:app:0")
	f.put("which one")
	f.press("enter") // goes on to the default
	f.put("web")
	f.press("enter")
	f.put("web, api ,")
	f.formTo(partTag)
	f.put("x")
	f.press("enter")
	f.put("y,")
	f.pressPart("add:ops")
	f.pressPart("os:linux")
	f.pressPart("os:macos")
	f.pressPart("sh:powershell")
	f.formTo(partSave)
	f.press("enter")

	got := saved(t, path, "deploy")
	wantSnippet(t, got, snippets.Snippet{Name: "deploy", Command: "ship {{app}}\necho done",
		Tags: []string{"x", "y", "ops"}, OS: []string{"linux", "macos"}, Shell: "powershell"})
	wantVar(t, got.Variables["app"], "which one", "web", "web", "api")

	// Edit shows all of it again.
	b := f.model.readSnippets(f.client.Focused())
	e, _ := b.find(snippetID + ownSource + "/deploy")
	f.model.editSnippet(b, &e)
	f.model.View()
	f.wantShown(got)
}

func wantSnippet(t *testing.T, got, want snippets.Snippet) {
	t.Helper()
	if got.Name != want.Name || got.Kind != want.Kind || got.Command != want.Command || got.Shell != want.Shell ||
		!slices.Equal(got.Tags, want.Tags) || !slices.Equal(got.OS, want.OS) {
		t.Errorf("saved %+v, want %+v", got, want)
	}
}

func wantVar(t *testing.T, got snippets.Variable, comment, preset string, choices ...string) {
	t.Helper()
	if got.Comment != comment || got.Default != preset || !slices.Equal(got.Choices, choices) {
		t.Errorf("variable %+v", got)
	}
}

// wantShown compares what the form shows with a saved snippet.
func (f *fixture) wantShown(want snippets.Snippet) {
	f.t.Helper()
	form := f.form()
	shown := snippets.Snippet{Name: form.name.String(), Command: form.body(), Tags: form.tags, OS: form.os, Shell: form.shell}
	wantSnippet(f.t, shown, want)
	if got := form.vars["app"].values(); got != [3]string{"which one", "web", "web, api"} {
		f.t.Errorf("variable shows %q", got)
	}
	if form.modified() {
		f.t.Error("modified without a change")
	}
}

func TestSnippetFormByMouse(t *testing.T) {
	f, path := newSnippet(t, wide, 40)
	f.put("note")
	f.clickPart("kind:text")
	f.clickPart(partText)
	f.put("say {{what}}")
	f.clickPart("var:what:0")
	f.put("words")
	f.clickPart("var:what:1")
	f.put("hi")
	f.clickPart("var:what:2")
	f.put("hi, ho")
	f.clickPart(partTag)
	f.put("one,two,")
	f.clickPart("tagx:one")
	f.clickPart("add:ops")
	f.clickPart("os:windows")
	f.clickPart("os:linux")
	f.clickPart("os:windows")
	if strings.Contains(f.screen(), "Written for") {
		t.Error("a text has no shell")
	}
	f.clickText("Save")

	got := saved(t, path, "note")
	v := got.Variables["what"]
	if got.Kind != "text" || got.Command != "say {{what}}" || !slices.Equal(got.Tags, []string{"two", "ops"}) ||
		!slices.Equal(got.OS, []string{"linux"}) || got.Shell != "" || v.Comment != "words" || v.Default != "hi" ||
		!slices.Equal(v.Choices, []string{"hi", "ho"}) {
		t.Errorf("saved %+v", got)
	}
}

func TestSnippetTextGrowsAndScrolls(t *testing.T) {
	f, _ := newSnippet(t, wide, 50)
	rows := func() int { return f.form().shownRows(f.model) }
	f.formTo(partText)
	if rows() != 1 {
		t.Errorf("%d rows of nothing", rows())
	}
	for i := range 12 {
		f.put("line")
		f.put(strings.Repeat("!", i))
		f.press("enter")
		if want := min(i+2, snippetRowsMost); rows() != want {
			t.Fatalf("%d rows after %d lines, want %d", rows(), i+1, want)
		}
	}
	f.put("last")
	f.says("last")
	if strings.Contains(f.screen(), "line!!\n") {
		t.Error("the first lines still show")
	}
	f.press("ctrl+home")
	f.says("line!")
	f.model.View()
	x, y := f.find("form:" + partText)
	f.send(tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
	f.settle()
	if strings.Contains(f.screen(), "│ line ") {
		t.Error("the wheel did not scroll the text")
	}
	f.clickPart("large")
	if rows() <= snippetRowsMost {
		t.Errorf("large shows %d rows", rows())
	}
	if f.form().window(f.model).width != snippetLargeWidth {
		t.Error("the window did not grow")
	}
	f.clickPart("large")
	if rows() != snippetRowsMost {
		t.Errorf("smaller shows %d rows", rows())
	}
}

func TestSnippetVariables(t *testing.T) {
	f, path := newSnippet(t, wide, 40)
	f.put("zq")
	f.formTo(partText)
	f.put("a {{one}")
	if strings.Contains(f.screen(), "Asks for") {
		t.Error("a name that is not closed")
	}
	f.put("}")
	f.says("Asks for")
	if f.form().focus != partText {
		t.Error("typing lost the focus")
	}
	f.formTo("var:one:0")
	f.put("first")
	// Out of the text for a moment, and back.
	f.formTo(partText)
	f.press("backspace")
	f.says("{{name}} asks for a value")
	f.put("}")
	if got := f.form().vars["one"].comment.String(); got != "first" {
		t.Errorf("comment %q", got)
	}
	// Renamed: the new one starts empty.
	f.press("ctrl+a")
	f.put("a {{two}} {{three}}")
	f.formTo("var:two:0")
	f.put("second")
	f.press("ctrl+s")
	got := saved(t, path, "zq")
	if len(got.Variables) != 1 || got.Variables["two"].Comment != "second" {
		t.Errorf("saved %+v", got.Variables)
	}

	// Removed in an edit, it goes when saved.
	f.press("esc")
	f.searchSnippets("zq")
	f.clickText("Edit")
	f.formTo(partText)
	f.press("ctrl+a")
	f.put("a {{three}}")
	f.press("ctrl+s")
	if got := saved(t, path, "zq"); len(got.Variables) != 0 {
		t.Errorf("saved %+v", got.Variables)
	}
}

func TestSnippetTagChips(t *testing.T) {
	f, path := newSnippet(t, wide, 40)
	f.put("t")
	f.formTo(partText)
	f.put("ls")
	f.formTo(partTag)
	f.typeText("aa")
	f.press("enter")
	f.typeText("bb,")
	f.typeText("cc")
	f.press("enter")
	f.press("backspace") // the field is empty
	if got := f.form().tags; !slices.Equal(got, []string{"aa", "bb"}) {
		t.Errorf("chips %q", got)
	}
	f.clickPart("tagx:aa")
	f.pressPart("tagx:bb")
	if f.form().focus != partTag || len(f.form().tags) != 0 {
		t.Errorf("focus %q, chips %q", f.form().focus, f.form().tags)
	}
	f.typeText("op")
	f.says("+ ops")
	f.press("backspace", "backspace")
	f.typeText("zz") // still typed when saved
	f.press("ctrl+s")
	if got := saved(t, path, "t").Tags; !slices.Equal(got, []string{"zz"}) {
		t.Errorf("saved %q", got)
	}
}

func TestSnippetForPowerShellIsOfferedThere(t *testing.T) {
	f, path, id := snipping(t, wide, 40, "")
	f.program(id, "pwsh")
	f.press("ctrl+b", "&")
	f.clickText("New")
	f.put("procs")
	f.formTo(partText)
	f.put("Get-Process")
	f.press("ctrl+s")
	if got := saved(t, path, "procs").Shell; got != "powershell" {
		t.Errorf("shell %q", got)
	}
	f.press("esc", "ctrl+b", "&")
	if got := f.snippetNames(); !slices.Contains(got, "procs") {
		t.Errorf("listed %q", got)
	}
	// Changing keeps the stored shell, also in a terminal of another one.
	f.press("esc")
	f.program(id, "bash")
	b := f.model.readSnippets(id)
	e, _ := b.find(snippetID + ownSource + "/procs")
	f.model.editSnippet(b, &e)
	f.put(" x")
	f.press("ctrl+s")
	if got := saved(t, path, "procs").Shell; got != "powershell" {
		t.Errorf("shell after edit %q", got)
	}
}

func TestSnippetCancelAsksWhenChanged(t *testing.T) {
	f, path := newSnippet(t, wide, 40)
	f.press("esc")
	f.goList()
	f.clickText("New")
	f.put("n")
	f.press("esc")
	f.says("Discard changes?")
	f.press("esc")
	if f.form().name.String() != "n" {
		t.Error("the text is gone")
	}
	f.clickText("Cancel")
	f.says("Discard changes?")
	f.clickText("Discard")
	f.goList()
	if len(loaded(t, path)) != 5 {
		t.Error("something was written")
	}
}

// secret is made up while the test runs, so that no file holds one.
func secret() string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	var b strings.Builder
	for range 36 {
		b.WriteByte(letters[rand.IntN(len(letters))])
	}
	return b.String()
}

func TestSnippetWarnsOfASecret(t *testing.T) {
	for _, text := range []string{"export TOKEN=" + secret(), "curl -u x ghp_" + secret(), "mysql --password " + secret()} {
		f, path := newSnippet(t, wide, 40)
		f.put("s")
		f.formTo(partText)
		f.put(text)
		f.press("ctrl+s")
		f.says("looks like a password or token")
		f.says("Save anyway")
		if form := f.form(); strings.Contains(fmt.Sprint(form.msgs, form.messagesAt(partText)), text[len(text)-36:]) {
			t.Error("the warning repeats the secret")
		}
		if len(loaded(t, path)) != 5 {
			t.Fatal("written without asking")
		}
		f.clickText("Save anyway")
		if saved(t, path, "s").Command != text {
			t.Error("not written")
		}
	}
	for _, text := range []string{"export TOKEN={{token}}", "curl -H \"Authorization: Bearer $TOKEN\"", "passwd root", "git switch task-a-longer-name-of-a-branch"} {
		if secretText.MatchString(text) {
			t.Errorf("%q is no secret", text)
		}
	}
}

func TestSnippetKeepsWhatItDoesNotShow(t *testing.T) {
	f, path, _ := snipping(t, wide, 40, "")
	writeSnippets(t, snippetFile(path, "s"), `name: s
text: "{{script:a/b.sh}} {{x}}" # mine
confirm: true
files: "*.go"
keys: {qatlas: ctrl+1}
future: kept
variables:
  x: {comment: c, extra: kept}
  other: {comment: kept}
translations:
  de: {name: s-de}
`)
	f.searchSnippets("s")
	f.clickText("Edit")
	f.put("2")
	f.formTo("var:x:1")
	f.put("def")
	f.press("ctrl+s")
	got := content(t, snippetFile(path, "s"))
	for _, want := range []string{"name: s2", "{{script:a/b.sh}} {{x}}", "# mine", "confirm: true", "files:", "qatlas: ctrl+1",
		"future: kept", "extra: kept", "other:", "name: s-de", "default: def"} {
		if !strings.Contains(got, want) {
			t.Errorf("file lacks %q:\n%s", want, got)
		}
	}
}

// otherSource is a second source of the collection.
func otherSource(t *testing.T, f *fixture, path string, readonly bool) (snippetBook, snippetEntry) {
	t.Helper()
	files := map[string]string{snippets.SourceFile: "name: Team\n", "snippets/shared.yaml": "name: shared\ntext: uptime\n"}
	if addSource(t, path, "team", files); !readonly {
		mayWrite(t, path, "team")
	}
	b := f.model.readSnippets(f.client.Focused())
	e, ok := b.find(snippetID + "team/shared")
	if !ok {
		t.Fatalf("no snippet of the team in %+v", b.all)
	}
	return b, e
}

func team(t *testing.T, path string) []snippets.Stored {
	t.Helper()
	source, err := snippets.NewSource(filepath.Join(strings.TrimSuffix(path, ".yaml"), "team"))
	if err != nil {
		t.Fatal(err)
	}
	contents, err := source.Load()
	if err != nil {
		t.Fatal(err)
	}
	return contents.Snippets
}

func TestSnippetFormSource(t *testing.T) {
	f, path, _ := snipping(t, wide, 40, "")
	b, _ := otherSource(t, f, path, false)
	f.model.editSnippet(b, nil)
	f.says("Source")
	f.says("● Mine")
	f.put("mine first")
	f.formTo(partText)
	f.put("ls")
	f.pressPart("in:team")
	f.says("everyone who uses Team gets it")
	f.press("ctrl+s")
	if got := team(t, path); len(got) != 2 || len(loaded(t, path)) != 0 {
		t.Errorf("team %+v, own %+v", got, loaded(t, path))
	}

	// A snippet that is edited is written where it is, or moved.
	b, e := otherSource(t, f, path, false)
	f.model.editSnippet(b, &e)
	f.clickPart("in:" + ownSource)
	f.press("ctrl+s")
	if got := loaded(t, path); len(got) != 1 || got[0].Command != "uptime" {
		t.Errorf("own %+v", got)
	}
}

func TestSnippetOwnVersionWithoutWriteAccess(t *testing.T) {
	f, path, _ := snipping(t, wide, 40, "")
	b, e := otherSource(t, f, path, true)
	f.model.editSnippet(b, &e)
	f.says("your own version, it replaces the one from Team")
	f.says("Source")
	f.says(" Mine ")
	f.lacks("○ Mine") // only one source can be written
	f.lacks("● Mine")
	f.formTo(partText)
	f.put(" -p")
	f.press("ctrl+s")
	got := loaded(t, path)
	if len(got) != 1 || got[0].Command != "uptime -p" || got[0].Replaces != "team/"+e.ID {
		t.Errorf("own %+v", got)
	}
	if was := team(t, path); was[0].Command != "uptime" {
		t.Errorf("the original was written: %+v", was)
	}
}

func TestSnippetFormNarrow(t *testing.T) {
	f, path, _ := snipping(t, 40, 20, "", func(s *Sidebar) { s.Narrow = nil })
	f.press("ctrl+b", "&")
	f.clickText("New")
	f.says("Source")
	f.says(" Mine ")
	f.put("n")
	f.formTo(partText)
	f.put("ls {{dir}}")
	f.formTo("var:dir:2")
	f.says("Choices (a, b)")
	f.put("a,b")
	f.formTo("sh:powershell")
	f.says("PowerShell")
	f.formTo("sh:sh")
	f.formTo(partName)
	f.says("Name")
	b, e := otherSource(t, f, path, true)
	f.press("ctrl+s")
	if got := saved(t, path, "n").Variables["dir"].Choices; !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("choices %q", got)
	}
	// The title has no room for the whole note, the content says it.
	f.model.editSnippet(b, &e)
	f.says("your own version")
}

func TestOwnVersionKeepsCommentsAndUnknownKeys(t *testing.T) {
	f, path, _ := threeSources(t, "linux", wide, 30)
	writeSnippets(t, sourceFile(path, "qatlas", "undo"),
		"# keeps the files\nname: undo last commit\ntext: git reset --soft HEAD~1\nlater: yes\n")
	f.searchSnippets("undo")
	f.clickText("Edit")
	f.formTo(partText)
	f.put(" -q")
	// The original changes under the form, which then says so and saves on the next try.
	writeSnippets(t, sourceFile(path, "qatlas", "undo"),
		"# keeps the files\nname: undo last commit\ntext: git reset --soft HEAD~1\nlater: no\n")
	f.press("ctrl+s")
	f.says("changed meanwhile")
	f.press("ctrl+s")
	got := content(t, snippetFile(path, "undo-last-commit"))
	for _, want := range []string{"# keeps the files", "later: no", "-q", "replaces: qatlas/undo"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}
