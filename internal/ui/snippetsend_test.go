package ui

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const shelf = "/home/ada/.qatlas/crew/cache/scripts"

// keeper keeps scripts as the server of another machine does.
type keeper struct {
	names []string
	texts []string
	hangs bool // the answer to a script does not come
}

func (k *keeper) serve(s *clienttest.Server, dir string) {
	between := "/"
	if strings.Contains(dir, `\`) {
		between = `\`
	}
	s.Answer(api.MethodScriptFolder, func(json.RawMessage) (any, string) { return api.ScriptFolder{Path: dir}, "" })
	s.Answer(api.MethodScriptKeep, func(raw json.RawMessage) (any, string) {
		var p api.ScriptKeep
		_ = json.Unmarshal(raw, &p)
		k.names, k.texts = append(k.names, p.Name), append(k.texts, string(p.Data))
		if k.hangs {
			return clienttest.Silent, ""
		}
		return api.ScriptKept{Path: dir + between + api.ScriptFile(p.Name, p.Data)}, ""
	})
}

func (k *keeper) wants(t *testing.T, texts ...string) {
	t.Helper()
	if strings.Join(k.texts, "|") != strings.Join(texts, "|") {
		t.Errorf("the machine got %q, want %q", k.texts, texts)
	}
	k.names, k.texts = nil, nil
}

func atShelf(name, text string) string { return shelf + "/" + api.ScriptFile(name, []byte(text)) }

// scriptingAway is scripting with the terminal on a machine with this system.
func scriptingAway(t *testing.T, system, program string, files map[string]string, set ...func(*Sidebar)) (*fixture, string, *keeper) {
	t.Helper()
	set = append(set, func(s *Sidebar) { s.Host = "build" })
	f, path, id := snippingOn(t, system, wide, 40, "", set...)
	for at, text := range files {
		writeSnippets(t, ownFile(path, at), text)
	}
	f.program(id, program)
	k := &keeper{}
	k.serve(f.server, shelf)
	return f, path, k
}

func (f *fixture) refusedWith(why string) {
	f.t.Helper()
	if h := f.model.hint; !h.bad || !strings.Contains(h.text, why) {
		f.t.Errorf("says %q, want %q", h.text, why)
	}
	if f.model.scripts != nil {
		f.t.Error("still waits")
	}
}

func TestScriptGoesToTheMachineOfTheTerminal(t *testing.T) {
	f, path, k := scriptingAway(t, "linux", "bash", map[string]string{
		"scripts/backup/db.sh": echoScript, "scripts/backup/db.sh.yaml": "args: \"{{database}}\"\n",
		"scripts/other.sh":    "echo other\n",
		"snippets/night.yaml": "name: night\ntext: bash {{script:backup/db.sh}} shop\n"})
	pane := f.client.Focused()
	f.searchSnippets("db.sh")
	f.press("enter")
	f.settle()
	f.says(shelf) // before anything is there
	k.wants(t)
	f.put("shop")
	f.press("enter")
	f.wantSent(pasted(t, pane, "/bin/sh '"+atShelf("db.sh", echoScript)+"' 'shop'"))
	k.wants(t, echoScript)

	want := pasted(t, pane, "bash '"+atShelf("db.sh", echoScript)+"' shop")
	if got := f.inserted("night"); got != want {
		t.Errorf("sent %s, want %s", got, want)
	}
	k.wants(t, echoScript)
	const next = "echo next\n"
	writeSnippets(t, ownFile(path, "scripts/backup/db.sh"), next)
	if got, want := f.inserted("night"), pasted(t, pane, "bash '"+atShelf("db.sh", next)+"' shop"); got != want {
		t.Errorf("sent %s, want %s", got, want)
	}
	k.wants(t, next)

	f.runSnippetNamed("night")
	f.wantSent(pasted(t, pane, "bash '"+atShelf("db.sh", next)+"' shop"), entered(t, pane))
}

func TestScriptCallIsForTheSystemThere(t *testing.T) {
	f, _, k := scriptingAway(t, "windows", "powershell.exe", map[string]string{
		"scripts/a b.ps1": "$args\n", "scripts/b": "#!/bin/sh\n"})
	const dir = `C:\Users\ada\.qatlas\crew\cache\scripts`
	k.serve(f.server, dir)
	want := pasted(t, f.client.Focused(), `& '`+dir+`\`+api.ScriptFile("a b.ps1", []byte("$args\n"))+`'`)
	if got := f.inserted("a b"); got != want {
		t.Errorf("sent %s, want %s", got, want)
	}
	k.wants(t, "$args\n")
	b := f.model.readSnippets(f.client.Focused())
	if e, ok := b.find(snippetID + ownSource + "/script:b"); !ok || b.problem(e) == "" {
		t.Error("a script whose ending names no program for Windows is offered")
	}
}

func TestForeignScriptWaitsForTheYes(t *testing.T) {
	f, path, k := scriptingAway(t, "linux", "bash", map[string]string{"scripts/own.sh": "echo own\n"})
	const text = "echo first\n"
	addSource(t, path, "bad", map[string]string{"scripts/clean.sh": text})
	f.runSnippetNamed("clean.sh")
	f.settle()
	f.says(firstRun)
	f.says(shelf)
	k.wants(t)
	f.press("esc")
	f.wantSent()
	k.wants(t)

	f.runSnippetNamed("clean.sh")
	f.settle()
	f.press("enter")
	f.wantSent(pasted(t, f.client.Focused(), "sh '"+atShelf("clean.sh", text)+"'"), entered(t, f.client.Focused()))
	k.wants(t, text)

	// What the person has not seen does not go there.
	file := filepath.Join(strings.TrimSuffix(path, ".yaml"), "bad", "scripts", "clean.sh")
	writeSnippets(t, file, "echo second\n")
	f.runSnippetNamed("clean.sh")
	f.settle()
	f.says("echo second")
	writeSnippets(t, file, "echo third\n")
	f.press("enter")
	f.says("changed meanwhile")
	f.wantSent()
	k.wants(t)
}

func TestScriptChangedBehindTheValues(t *testing.T) {
	f, path, k := scriptingAway(t, "linux", "bash", map[string]string{
		"scripts/a.sh": echoScript, "scripts/a.sh.yaml": "args: \"{{one}}\"\n"})
	f.searchSnippets("a.sh")
	f.press("enter")
	f.settle()
	f.put("1")
	writeSnippets(t, ownFile(path, "scripts/a.sh"), "echo other\n")
	f.press("enter")
	f.says("changed meanwhile")
	f.wantSent()
	k.wants(t)
}

func TestScriptNeedsAServerThatTakesIt(t *testing.T) {
	files := map[string]string{"scripts/a.sh": echoScript, "snippets/uses.yaml": "name: uses\ntext: sh {{script:a.sh}}\n",
		"snippets/plain.yaml": "name: plain\ntext: ls\n"}
	path := filepath.Join(t.TempDir(), "snippets")
	for at, text := range files {
		writeSnippets(t, filepath.Join(path, ownSource, filepath.FromSlash(at)), text)
	}
	side := &Sidebar{Narrow: func() int { return 0 }, SnippetsDir: path, Host: "build"}
	f := startOn(t, "linux", wide, 30, side, onePane, proto.CapScripts)
	f.program(f.client.Focused(), "bash")
	for _, name := range []string{"a.sh", "uses"} {
		f.searchSnippets(name)
		f.press("enter")
		if d, ok := f.model.pop.(*dialog); !ok || d.title != outdatedTitle || !strings.Contains(d.lines[0], "Running scripts") {
			t.Errorf("%s: no offer to update, but %+v", name, f.model.pop)
		}
		f.press("esc")
		f.wantSent()
	}
	f.wantSentFor("plain", pasted(t, f.client.Focused(), "ls"))
}

func (f *fixture) wantSentFor(name, want string) {
	f.t.Helper()
	if got := f.inserted(name); got != want {
		f.t.Errorf("sent %s, want %s", got, want)
	}
}

func TestScriptIsNotPutElsewhere(t *testing.T) {
	for name, c := range map[string]struct {
		during func(f *fixture)
		why    string
	}{
		"program": {func(f *fixture) { f.program(f.client.Focused(), "vim") }, "another program"},
		"ssh":     {func(f *fixture) { f.program(f.client.Focused(), "ssh") }, "ssh runs"},
		"typing":  {func(f *fixture) { f.send(tea.KeyPressMsg{Code: 'x', Text: "x"}) }, "you typed"},
		"pasting": {func(f *fixture) { f.send(tea.PasteMsg{Content: "x"}) }, "you typed"},
		"pane": {func(f *fixture) {
			f.server.Change(func(s *state.Session) { _, _ = s.SplitPane(f.client.Focused(), state.Right, 0) })
			f.settle()
			f.model.focusPane(f.otherPane())
			f.settle()
		}, "another place"},
		"late": {func(f *fixture) { f.send(scriptsLate{f.model.scripts}) }, "does not answer"},
	} {
		t.Run(name, func(t *testing.T) {
			f, _, k := scriptingAway(t, "linux", "bash", map[string]string{"scripts/a.sh": echoScript})
			k.hangs = true
			f.runSnippetNamed("a.sh")
			f.settle()
			w := f.model.scripts
			if w == nil || len(k.texts) != 1 {
				t.Fatalf("no script is on its way, %q", k.texts)
			}
			f.wantSent()
			f.searchSnippets("a.sh")
			f.press("enter")
			if !strings.Contains(f.model.hint.text, "still on its way") {
				t.Errorf("says %q", f.model.hint.text)
			}
			c.during(f)
			f.requests()
			if f.model.scripts == w {
				f.model.sendScripts(w, nil, f.model.pasteSnippet) // as its answer does
			}
			f.wantSent()
			f.refusedWith(c.why)
		})
	}
}

func (f *fixture) otherPane() state.ID {
	for _, id := range f.paneIDs() {
		if id != f.client.Focused() {
			return id
		}
	}
	f.t.Fatal("only one pane")
	return ""
}

func TestScriptRefusedByTheServer(t *testing.T) {
	f, _, _ := scriptingAway(t, "linux", "bash", map[string]string{"scripts/a.sh": echoScript})
	f.server.Answer(api.MethodScriptKeep, func(json.RawMessage) (any, string) { return "the disk is full", api.CodeInvalid })
	f.searchSnippets("a.sh")
	f.press("enter")
	f.wantSent()
	f.refusedWith("the disk is full")
	f.server.Answer(api.MethodScriptKeep, func(json.RawMessage) (any, string) { return api.ScriptKept{Path: "/a\nb"}, "" })
	f.searchSnippets("a.sh")
	f.press("enter")
	f.wantSent()
	f.refusedWith(badPathText)
}

// sendingScript shows the other machine with a script on its way there.
func (f *fleet) sendingScript(t *testing.T) *keeper {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "snippets")
	writeSnippets(t, filepath.Join(dir, ownSource, "scripts", "a.sh"), echoScript)
	f.model.side.SnippetsDir = dir
	f.goTo("one")
	k := &keeper{hangs: true}
	k.serve(f.servers["one"], shelf)
	b := f.model.readSnippets(f.model.client.Focused())
	b.system = "linux" // these servers do not name theirs
	e, ok := b.find(snippetID + ownSource + "/script:a.sh")
	if !ok {
		t.Fatal(b.problems)
	}
	f.send(does(func(m *Model) { m.useSnippet(b, e, true) }))
	f.settle()
	if f.model.scripts == nil || len(k.texts) != 1 {
		t.Fatalf("no script is on its way: %s", f.model.hint.text)
	}
	f.quiet()
	return k
}

func TestScriptEndsWithItsMachine(t *testing.T) {
	for name, c := range map[string]struct {
		leave func(f *fleet)
		why   string
	}{
		"switch": {func(f *fleet) { f.goTo("") }, "you left one"},
		"loss":   {func(f *fleet) { f.servers["one"].Close(); f.settle(); f.pass(scriptLimit) }, "Nothing was put in"},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f := newFleet(t, "one")
				f.sendingScript(t)
				c.leave(f)
				f.refusedWith(c.why)
				for _, target := range []string{"", "one"} {
					for _, r := range f.got(target) {
						if strings.HasPrefix(r, api.MethodPanePaste) || strings.HasPrefix(r, api.MethodPaneKey) {
							t.Errorf("%q got %s", target, r)
						}
					}
				}
			})
		})
	}
}

func TestScriptForAPrompt(t *testing.T) {
	f, _, k := scriptingAway(t, "linux", "bash", map[string]string{"scripts/a.sh": echoScript,
		"snippets/say.yaml": "name: say\nkind: text\ntext: Read {{script:a.sh}} first.\n"})
	pane := f.client.Focused()
	f.server.Describe(api.Pane{ID: pane, Status: api.StatusRunning, Agent: promptAgent, Program: "bash"})
	f.settle()
	editor, err := newPromptEditor("")
	if err != nil {
		t.Fatal(err)
	}
	prompt := f.model.addPrompt(pane)
	prompt.editor = editor
	f.actions("say")
	f.press("enter")
	f.wantSent()
	if got, want := f.promptText(), "Read "+atShelf("a.sh", echoScript)+" first."; got != want {
		t.Errorf("the prompt is %q, want %q", got, want)
	}
	k.wants(t, echoScript)

	k.hangs = true
	f.actions("say")
	f.press("enter")
	f.settle()
	w := f.model.scripts
	if w == nil {
		t.Fatal("no script is on its way")
	}
	f.model.removePrompt(prompt)
	f.model.sendScripts(w, nil, f.model.snippetToPrompt) // as its answer does
	f.wantSent()
	f.refusedWith("The prompt was closed")
}
