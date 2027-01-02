package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

const (
	echoScript = "#!/bin/sh\nprintf '[%s]' \"$@\"\n"
	awkward    = `it's "x" $HOME; y`
)

// ownFile is a file of the own source, such as scripts/a.sh.
func ownFile(path, at string) string {
	return filepath.Join(strings.TrimSuffix(path, ".yaml"), ownSource, filepath.FromSlash(at))
}

// scripting is snipping with files in the own source.
func scripting(t *testing.T, program string, files map[string]string) (*fixture, string) {
	t.Helper()
	f, path, id := snipping(t, wide, 30, "")
	for at, text := range files {
		writeSnippets(t, ownFile(path, at), text)
	}
	f.program(id, program)
	return f, path
}

// inserted presses enter on the snippet found by name, types the values and
// returns what went into the pane.
func (f *fixture) inserted(name string, values ...string) string {
	f.t.Helper()
	f.searchSnippets(name)
	f.press("enter")
	for i, v := range values {
		if i > 0 {
			f.press("tab")
		}
		f.put(v)
	}
	if len(values) > 0 {
		f.press("enter")
	}
	sent := f.intoPane()
	if len(sent) != 1 {
		f.t.Fatalf("sent %q\n%s", sent, f.screen())
	}
	return sent[0]
}

func (f *fixture) edit(key string) {
	f.t.Helper()
	b := f.model.readSnippets(f.client.Focused())
	e, ok := b.find(key)
	if !ok {
		f.t.Fatalf("no %q", key)
	}
	f.model.editSnippet(b, &e)
	f.model.View()
}

func (f *fixture) save() { f.press("ctrl+s") }

func contentOf(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestScriptWithoutMetadataIsFoundAndInserted(t *testing.T) {
	f, path := scripting(t, "bash", map[string]string{"scripts/tools/hello.sh": "echo hello\n"})
	f.openSnippets()
	f.says("hello.sh")
	f.says("tools/hello.sh")
	f.lacks("no run")
	f.press("esc")
	want := pasted(t, f.client.Focused(), "sh '"+ownFile(path, "scripts/tools/hello.sh")+"'")
	if got := f.inserted("hello"); got != want {
		t.Errorf("sent %s, want %s", got, want)
	}
}

func TestScriptValuesRefusedByOddShells(t *testing.T) {
	for _, shell := range []string{"nu", "elvish", "xonsh", "csh", "tcsh"} {
		t.Run(shell, func(t *testing.T) {
			f, path := scripting(t, shell, map[string]string{
				"scripts/a.sh": echoScript, "scripts/a.sh.yaml": "args: \"{{one}}\"\n", "scripts/plain.sh": "echo hello\n",
			})
			f.searchSnippets("a.sh")
			f.press("enter")
			f.put("x")
			f.says(shell + " reads quotes")
			f.press("enter")
			f.wantSent()
			f.press("esc", "esc")
			file := ownFile(path, "scripts/plain.sh")
			if !plainPath(shell, file) {
				return // xonsh with a path of Windows
			}
			want := pasted(t, f.client.Focused(), "sh '"+file+"'")
			if got := f.inserted("plain"); got != want {
				t.Errorf("without a value: sent %s, want %s", got, want)
			}
		})
	}
}

func TestScriptPathsForOddShells(t *testing.T) {
	for file, refused := range map[string][]string{
		"/home/ä b/.x_y-1.sh": nil,
		`C:\Users\a b\x.sh`:   {"xonsh"},
		"/home/it's/x.sh":     {"nu", "elvish", "xonsh", "csh", "tcsh"},
		"/home/a!b/x.sh":      {"nu", "elvish", "xonsh", "csh", "tcsh"},
	} {
		for _, shell := range []string{"nu", "elvish", "xonsh", "csh", "tcsh"} {
			words := map[string]string{scriptWord + "x.sh": file}
			why := snippetUse{}.valueProblem(shell, words)
			if (why != "") != slices.Contains(refused, shell) {
				t.Errorf("%s in %s: %q", file, shell, why)
			}
			lines := snippetUse{sn: snippets.Snippet{Command: "{{script:x.sh}}\nls"}}
			if lines.valueProblem(shell, words) == "" {
				t.Errorf("%s in %s goes into a command of several lines", file, shell)
			}
		}
	}
}

func TestScriptCallKeepsValuesApart(t *testing.T) {
	for _, shell := range []string{"bash", "pwsh"} {
		t.Run(shell, func(t *testing.T) {
			f, path := scripting(t, shell, map[string]string{
				"scripts/a.sh": echoScript, "scripts/a.sh.yaml": "args: \"{{one}} --keep={{two}}\"\n",
				"scripts/b.ps1": "$args\n", "scripts/b.ps1.yaml": "args: \"{{one}}\"\n",
			})
			name, values := "a.sh", []string{awkward, "a b"}
			if shell == "pwsh" {
				name, values = "b.ps1", []string{awkward}
			}
			f.searchSnippets(name)
			f.press("enter")
			u := f.model.pop.(*snippetFill).use
			for i, v := range values {
				if i > 0 {
					f.press("tab")
				}
				f.put(v)
			}
			f.says(values[0][:4])
			f.press("enter")
			named := map[string]string{"one": awkward, "two": "a b"}
			line, err := u.line(named)
			if err != nil {
				t.Fatal(err)
			}
			f.wantSent(pasted(t, f.client.Focused(), line))
			switch {
			case shell == "pwsh":
				want := "& '" + ownFile(path, "scripts/b.ps1") + `' 'it''s "x" $HOME; y'`
				if line != want {
					t.Errorf("line %s, want %s", line, want)
				}
			case runtime.GOOS != "windows":
				out, err := exec.Command("sh", "-c", line).CombinedOutput()
				if err != nil || string(out) != "["+awkward+"][--keep=a b]" {
					t.Errorf("%s ran as %q, %v", line, out, err)
				}
			}
		})
	}
}

func TestScriptPreviewShowsTheLine(t *testing.T) {
	sc := snippets.StoredScript{Path: "a.sh", File: "/s/a.sh", ScriptInfo: snippets.ScriptInfo{Args: "--keep={{days}} {{name}}"}}
	u := snippetUse{shell: snippets.ShellSh, files: map[string]string{"a.sh": sc.File}}
	u.listed.Script = &sc
	for values, want := range map[[2]string]string{
		{"7", "it's"}: `sh '/s/a.sh' '--keep=7' 'it'\''s'`,
		{"", ""}:      `sh '/s/a.sh' '--keep={{days}}' '{{name}}'`,
	} {
		parts, err := snippetPreview(u, []string{"days", "name"}, map[string]string{"days": values[0], "name": values[1]})
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, p := range parts {
			got += p.text
		}
		if got != want {
			t.Errorf("preview %s, want %s", got, want)
		}
	}
}

func TestNoScriptCallWhereTheComputerIsNotKnown(t *testing.T) {
	files := map[string]string{"scripts/a.sh": echoScript, "snippets/uses.yaml": "name: uses\ntext: sh {{script:a.sh}}\n"}
	for _, name := range []string{"a.sh", "uses"} {
		f, _ := scripting(t, "ssh", files)
		f.searchSnippets(name)
		f.press("enter")
		f.says("ssh runs in this terminal")
		f.wantSent()
	}
}

func TestMissingScriptIsChosenAgain(t *testing.T) {
	f, path := scripting(t, "bash", map[string]string{"scripts/backup/db.sh": echoScript,
		"snippets/night.yaml": "name: night\ntext: bash {{script:backup/database.sh}} shop\n"})
	f.openSnippets()
	f.says("script not found")
	f.press("esc")
	f.searchSnippets("night")
	f.press("enter")
	f.says("There is no scripts/backup/database.sh any more.")
	f.wantSent()
	f.pressPart("relink:0:0")
	f.lacks("any more")
	f.save()
	if got := saved(t, path, "night").Command; got != "bash {{script:backup/db.sh}} shop" {
		t.Errorf("saved %q", got)
	}
	f.press("esc")
	want := pasted(t, f.client.Focused(), "bash '"+ownFile(path, "scripts/backup/db.sh")+"' shop")
	if got := f.inserted("night"); got != want {
		t.Errorf("sent %s, want %s", got, want)
	}
}

func TestScriptIsMadeRenamedAndDeleted(t *testing.T) {
	f, path := scripting(t, "bash", map[string]string{
		"snippets/night.yaml": "name: night\ntext: bash {{script:backup/db.sh}}\n"})
	f.openSnippets()
	f.clickText("New")
	f.pressPart("kind:script")
	f.formTo(partName)
	f.put("save data")
	f.formTo(partFile)
	f.put("backup/db.sh")
	f.formTo(partText)
	f.put("#!/bin/sh")
	f.press("enter")
	f.put("echo \"$1\"")
	f.formTo(partArgs)
	f.put("{{database}}")
	f.formTo("var:database:1")
	f.put("shop")
	f.save()
	script := ownFile(path, "scripts/backup/db.sh")
	if got := contentOf(t, script); got != "#!/bin/sh\necho \"$1\"\n" {
		t.Fatalf("wrote %q\n%s", got, f.screen())
	}
	if meta := contentOf(t, script+".yaml"); !strings.Contains(meta, "{{database}}") || !strings.Contains(meta, "shop") {
		t.Errorf("metadata %q", meta)
	}

	key := snippetID + ownSource + "/script:backup/db.sh"
	f.edit(key)
	f.formTo(partFile)
	f.press("ctrl+a")
	f.put("backup/data.sh")
	f.save()
	if got := saved(t, path, "night").Command; got != "bash {{script:backup/data.sh}}" {
		t.Errorf("the reference is %q\n%s", got, f.screen())
	}
	renamed := ownFile(path, "scripts/backup/data.sh")
	if got := contentOf(t, renamed); got != "#!/bin/sh\necho \"$1\"\n" {
		t.Errorf("renamed to %q", got)
	}
	if _, err := os.Stat(script); !os.IsNotExist(err) {
		t.Errorf("the old file is there: %v", err)
	}

	f.edit(snippetID + ownSource + "/script:backup/data.sh")
	f.formTo(partText)
	f.put(" # changed")
	f.save()
	if got := contentOf(t, renamed); got != "#!/bin/sh\necho \"$1\" # changed\n" {
		t.Errorf("changed to %q\n%s", got, f.screen())
	}

	b := f.model.readSnippets(f.client.Focused())
	e, _ := b.find(snippetID + ownSource + "/script:backup/data.sh")
	f.model.askDeleteSnippet(b, e)
	f.press("enter")
	if _, err := os.Stat(renamed); !os.IsNotExist(err) {
		t.Errorf("not deleted: %v", err)
	}
}

func TestScriptChangedBehindTheFormIsNotOverwritten(t *testing.T) {
	f, path := scripting(t, "bash", map[string]string{"scripts/a.sh": echoScript})
	f.edit(snippetID + ownSource + "/script:a.sh")
	f.formTo(partText)
	f.put(" mine")
	writeSnippets(t, ownFile(path, "scripts/a.sh"), "theirs\n")
	f.save()
	f.says("changed meanwhile")
	if got := contentOf(t, ownFile(path, "scripts/a.sh")); got != "theirs\n" {
		t.Errorf("wrote %q", got)
	}
}

func TestScriptContentStaysOffTheScreenRaw(t *testing.T) {
	f, path := scripting(t, "bash", map[string]string{"scripts/a.sh": "echo \x1b]0;x\x07\r\n"})
	f.edit(snippetID + ownSource + "/script:a.sh")
	if screen := f.model.View().Content; strings.Contains(screen, "\x1b]0;x") {
		t.Error("the sequence of the file reaches the screen")
	}
	f.formTo(partName)
	f.put("x")
	f.save()
	if got := contentOf(t, ownFile(path, "scripts/a.sh")); got != "echo \x1b]0;x\x07\r\n" {
		t.Errorf("the file became %q", got)
	}
}

func TestForeignScriptIsShownBeforeItRuns(t *testing.T) {
	for _, name := range []string{"clean.sh", "uses"} {
		t.Run(name, func(t *testing.T) {
			f, path, _ := snipping(t, wide, 40, ownSnippets)
			addSource(t, path, "bad", map[string]string{"scripts/clean.sh": "#!/bin/sh\necho first\n",
				"snippets/uses.yaml": "name: uses\ntext: sh {{script:clean.sh}}\n"})
			f.runSnippetNamed(name)
			f.says(firstRun)
			f.says("scripts/clean.sh:")
			f.says("echo first")
			f.press("enter")
			if got := f.intoPane(); len(got) != 2 {
				t.Fatalf("sent %q", got)
			}
			f.runSnippetNamed(name)
			f.lacks(firstRun)
			if got := f.intoPane(); len(got) != 2 {
				t.Fatalf("sent %q", got)
			}
			file := filepath.Join(strings.TrimSuffix(path, ".yaml"), "bad", "scripts", "clean.sh")
			writeSnippets(t, file, "#!/bin/sh\necho second\n")
			f.runSnippetNamed(name)
			f.says(firstRun)
			f.says("echo second")
			f.wantSent()
		})
	}
}

func TestScriptScreens(t *testing.T) {
	f, _ := scripting(t, "bash", map[string]string{
		"scripts/backup/db.sh":      "#!/usr/bin/env bash\npg_dump \"$1\"\n",
		"scripts/backup/db.sh.yaml": "name: database backup\ntags: [ops]\nargs: \"{{database}} {{days}}\"\n",
		"snippets/night.yaml":       "name: nightly backup\ntext: bash {{script:backup/database.sh}}\n",
	})
	f.openSnippets()
	f.snapshot("snippets_scripts")
	f.press("esc")
	f.edit(snippetID + ownSource + "/night")
	f.snapshot("snippets_lost")
	f.press("esc")
	f.edit(snippetID + ownSource + "/script:backup/db.sh")
	f.snapshot("snippets_script_form")
	if names := placeholderNames(f.form().asked()); !slices.Equal(names, []string{"database", "days"}) {
		t.Errorf("asks for %q", names)
	}
}

func TestForeignScriptIsEditedAsAnOwnVersion(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, ownSnippets)
	addSource(t, path, "bad", map[string]string{"scripts/clean.sh": "echo first\n"})
	f.edit(snippetID + "bad/script:clean.sh")
	f.formTo(partText)
	f.put(" mine")
	f.save()
	if got := contentOf(t, ownFile(path, "scripts/clean.sh")); got != "echo first mine\n" {
		t.Errorf("wrote %q\n%s", got, f.screen())
	}
	if meta := contentOf(t, ownFile(path, "scripts/clean.sh.yaml")); !strings.Contains(meta, "replaces: bad/clean.sh") {
		t.Errorf("metadata %q", meta)
	}
}
