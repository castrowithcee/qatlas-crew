package ui

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const shellSnippets = `# mine
version: 1
snippets:
  - name: logs
    command: docker logs {{name}}
  - name: posix
    command: echo {{name}}
    shell: sh
  - name: ps
    command: Get-Item {{name}}
    shell: powershell
`

// shelled has the snippets above, and one for Windows alone, which the single
// file cannot say.
func shelled(t *testing.T, program string) (*fixture, state.ID) {
	t.Helper()
	f, path, id := snipping(t, wide, 30, shellSnippets)
	writeSnippets(t, snippetFile(path, "win"), "name: win\nos: [windows]\ntext: echo {{name}}\n")
	f.program(id, program)
	return f, id
}

func TestSnippetIsQuotedForTheShellItGoesInto(t *testing.T) {
	const inSh, inPS = `'it'\''s'`, `'it''s'`
	for _, c := range []struct{ name, program, snippet, want string }{
		{"all in sh", "bash", "logs", "docker logs " + inSh},
		{"all in PowerShell", "pwsh.exe", "logs", "docker logs " + inPS},
		{"all in an unknown program", "ssh", "logs", "docker logs " + inSh},
		{"Windows alone in an unknown program", "ssh", "win", "echo " + inPS},
		{"Windows alone in sh", "bash", "win", "echo " + inSh},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, id := shelled(t, c.program)
			f.searchSnippets(c.snippet)
			f.press("enter")
			f.put("it's")
			if got := f.shownLine(); got != c.want {
				t.Errorf("shown %q, want %q", got, c.want)
			}
			f.press("enter")
			f.wantSent(pasted(t, id, c.want))
		})
	}
}

func TestSnippetStoredShellIsOfferedOnlyThere(t *testing.T) {
	for program, want := range map[string][]string{
		"bash": {"logs", "posix", "win"}, "claude": {"logs", "posix", "win"}, "pwsh": {"logs", "ps", "win"},
	} {
		t.Run(program, func(t *testing.T) {
			f, _ := shelled(t, program)
			f.press("ctrl+b", "&")
			if got := f.snippetNames(); !slices.Equal(got, want) {
				t.Errorf("listed %q, want %q", got, want)
			}
		})
	}
}

// The program may change while the values are typed.
func TestSnippetFollowsTheShellWhileValuesAreTyped(t *testing.T) {
	f, _, id := snipping(t, wide, 30, shellSnippets)
	f.searchSnippets("logs")
	f.press("enter")
	f.put("it's")
	f.program(id, "pwsh")
	f.press("enter")
	f.wantSent(pasted(t, id, `docker logs 'it''s'`))

	f.searchSnippets("ps")
	f.press("enter")
	f.put("x")
	f.program(id, "bash")
	f.press("enter")
	f.wantSent()
}
