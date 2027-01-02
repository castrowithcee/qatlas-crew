package ui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

const quotedSnippet = `name: fetch
text: curl "https://example.com/{{version}}/file"
`

func TestSnippetWithAValueInQuotes(t *testing.T) {
	for program, want := range map[string]string{
		"bash": `curl "https://example.com/"'1 $(id)'"/file"`,
		"pwsh": "curl \"https://example.com/1 `$(id)/file\"",
	} {
		t.Run(program, func(t *testing.T) {
			f, path, pane := snipping(t, wide, 30, "")
			writeSnippets(t, snippetFile(path, "fetch"), quotedSnippet)
			f.program(pane, program)
			f.useFromList("fetch", "enter")
			f.put("1 $(id)")
			if got := f.shownLine(); got != want {
				t.Errorf("shown %q, want %q", got, want)
			}
			f.press("enter")
			f.wantSent(pasted(t, pane, want))
		})
	}
}

func TestSnippetPreviewOfQuotedValuesIsTheLine(t *testing.T) {
	for _, value := range []string{"it's \"x\" $y `z`", "plain-1", "two\nlines"} {
		for _, command := range []string{`echo "{{a}}"`, `echo '{{a}}'`, `echo "x {{a}} y"`, `echo 'x {{a}} y'`, `echo {{a}}`,
			`echo 'x'{{a}}'y'`} {
			for _, end := range []string{"", "\nls"} {
				previewIsTheLine(t, command+end, map[string]string{"a": value})
			}
		}
	}
}

func previewIsTheLine(t *testing.T, command string, values map[string]string) {
	t.Helper()
	for _, shell := range []string{snippets.ShellSh, snippets.ShellPowerShell} {
		sn := snippets.Snippet{Command: command, Shell: shell}
		if shell == snippets.ShellPowerShell && snippetProblem(sn) != "" {
			continue // a word of several quotes
		}
		want, err := snippetLine(sn, snippets.Values{Named: values})
		if err != nil {
			t.Fatal(command, shell, err)
		}
		parts, err := snippetPreview(snippetUse{sn: sn, shell: shell}, []string{"a"}, values)
		if err != nil {
			t.Fatal(command, shell, err)
		}
		got := ""
		for _, p := range parts {
			got += p.text
		}
		if got != want {
			t.Errorf("%s in %s: shown %q, inserted %q", command, shell, got, want)
		}
	}
}

func TestSnippetFormSaysWhatToDo(t *testing.T) {
	for text, want := range map[string]string{
		`echo "Done!" {{name}}`:  "in single quotes",
		"echo `{{name}}`":        "out of these quotes",
		"echo $$$${{name}}":      "Put quotes around the whole word",
		"# don't\necho {{name}}": "Remove the comment",
	} {
		f, path := newSnippet(t, wide, 40)
		f.put("s")
		f.formTo(partText)
		f.put(text)
		f.press("ctrl+s")
		f.says(want)
		if len(loaded(t, path)) != 5 {
			t.Errorf("%q was saved", text)
		}
	}
	f, path := newSnippet(t, wide, 40)
	f.put("s")
	f.formTo(partText)
	f.put(`echo "{{version}}"`)
	f.press("ctrl+s")
	if saved(t, path, "s").Command != `echo "{{version}}"` {
		t.Error("not saved")
	}
}

// The command is checked again for the shell that is in front when its line goes in.
func TestSnippetCheckedForTheShellAtThatTime(t *testing.T) {
	for program, command := range map[string]string{"bash": `echo "Done!" {{name}}`, "fish": `echo 'a\' {{name}}`} {
		t.Run(program, func(t *testing.T) {
			f, path, pane := snipping(t, wide, 30, "")
			writeSnippets(t, snippetFile(path, "c"), "name: c\ntext: |-\n  "+command+"\n")
			f.program(pane, "pwsh")
			f.useFromList("c", "enter")
			f.values()
			f.program(pane, program)
			f.put("x")
			f.press("enter")
			f.wantSent()
		})
	}
}
