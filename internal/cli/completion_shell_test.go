package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// shells run the printed script on the completion of hostile answers. %S is the
// script.
var shells = []struct{ name, script, harness string }{
	{"bash", "bash", `
_init_completion() { words=("${COMP_WORDS[@]}"); cword=$COMP_CWORD; cur=${COMP_WORDS[COMP_CWORD]}; }
source %S
COLUMNS=200
for type in 9 63 37; do
  for typed in "" w; do
    COMP_TYPE=$type COMP_WORDS=(qcrew tab focus "$typed") COMP_CWORD=3 COMP_LINE="qcrew tab focus $typed"
    __start_qcrew
    printf '%s\n' "${COMPREPLY[@]}"
  done
done
`},
	{"zsh", "zsh", `
compdef() { :; }
compadd() { :; }
_describe() { print -rl -- "${completions[@]}"; }
source %S
words=(qcrew tab focus "") CURRENT=4
_qcrew
`},
	{"fish", "fish", `
source %S
complete -C "qcrew tab focus "
`},
	{"powershell", "pwsh", `
Get-Content -Raw %S | Invoke-Expression
(TabExpansion2 "qcrew tab focus " 16).CompletionMatches | ForEach-Object { $_.CompletionText }
`},
}

// shellRun is what a shell wrote in a folder of its own.
type shellRun struct {
	dir, text string
	err       error
}

// runShell runs a shell in a new folder with these files, which is also its
// home and the first of its PATH. It fails the test if the shell made a file
// that the hostile names ask for.
func runShell(t *testing.T, shell string, files map[string]string, args ...string) shellRun {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if made, _ := filepath.Glob(filepath.Join(dir, "pwned*")); len(made) != 0 {
		t.Errorf("the shell ran %v", made)
	}
	return shellRun{dir, string(out), err}
}

// Each shell that this machine has must run nothing of what it reads.
func TestCompletionShellsRunNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the program that the shells call is a shell script")
	}
	var answer suggestions
	for i, name := range hostile {
		answer.add("w1:t"+string(rune('1'+i)), name)
	}
	answer.add("w2", "$(touch pwned6) `touch pwned7` ${IFS} %s \\")
	reply := strings.Join(answer.list, "\n") + "\n:4\n"
	for _, shell := range shells {
		t.Run(shell.name, func(t *testing.T) {
			path, err := exec.LookPath(shell.script)
			if err != nil {
				t.Skip(shell.script + " is not installed")
			}
			script, _ := ctl(t, "", 0, "completion", shell.name)
			run := runShell(t, path, map[string]string{
				"reply":       reply,
				"qcrew":       "#!/bin/sh\ncat \"$(dirname \"$0\")/reply\"\n",
				"script.ps1":  script,
				"harness.ps1": strings.ReplaceAll(shell.harness, "%S", "script.ps1"),
			}, "harness.ps1")
			out, err := run.text, run.err
			t.Logf("%s: %v\n%s", shell.name, err, out)
			// zsh escapes the colon of a value.
			if plain := strings.ReplaceAll(out, `\`, ""); err != nil || !strings.Contains(plain, "w1:t1") {
				t.Errorf("%s did not offer w1:t1: %v", shell.name, err)
			}
		})
	}
}

func TestCompletionWithoutDescriptions(t *testing.T) {
	emptyHome(t)
	out, _ := ctl(t, "", 0, cobra.ShellCompNoDescRequestCmd, "")
	if strings.Contains(out, "\t") || !strings.Contains(out, "session\n") {
		t.Errorf("got %q", out)
	}
}

// elvishEdit stands for the parts of elvish's edit: module that the script
// uses, which only an interactive elvish has.
const elvishEdit = `var edit: = (ns [
    &complex-candidate~={|v &display='' &code-suffix=''| echo 'candidate|'$v'|'$display'|'$code-suffix'|' }
    &complete-filename~={|@a| echo 'files|'(repr $@a) }
    &completion:=(ns [&arg-completer=[&]])])
`

func TestElvishCompletion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the program that the shell calls is a shell script")
	}
	path, err := exec.LookPath("elvish")
	if err != nil {
		t.Skip("elvish is not installed")
	}
	files := "files|qcrew pane focus ''\n"
	for _, tt := range []struct {
		name, reply, want string
		fail              bool
	}{
		{name: "descriptions and none", reply: "w1:p1\tsh $(touch pwned1) `touch pwned2`; touch pwned3 \"'\nw1:p2\n:4\n",
			want: "candidate|w1:p1|w1:p1  (sh $(touch pwned1) `touch pwned2`; touch pwned3 \"')| |\ncandidate|w1:p2|w1:p2| |\n"},
		{name: "files allowed", reply: "w1\n:0\n", want: "candidate|w1|w1| |\n"},
		{name: "no space", reply: "w1\n:6\n", want: "candidate|w1|w1||\n"},
		{name: "error", reply: "w1\n:1\n"},
		{name: "only the directive", reply: ":0\n", want: files},
		{name: "no space, nothing", reply: ":2\n", want: files},
		{name: "nothing, no files", reply: ":4\n"},
		{name: "no output"},
		{name: "failing program", reply: "w1\n:4\n", fail: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			script, _ := ctl(t, "", 0, "completion", "elvish")
			end := "cat \"$(dirname \"$0\")/reply\"\n"
			if tt.fail {
				end += "exit 1\n"
			}
			out := runShell(t, path, map[string]string{
				"qcrew":   "#!/bin/sh\nprintf '<%s>' \"$@\" > args\n" + end,
				"reply":   tt.reply,
				"harness": elvishEdit + script + "$edit:completion:arg-completer[qcrew] qcrew pane focus ''\n",
			}, "-norc", "harness")
			if out.err != nil || out.text != tt.want {
				t.Errorf("got %q, %v, want %q", out.text, out.err, tt.want)
			}
			if args, _ := os.ReadFile(filepath.Join(out.dir, "args")); string(args) != "<__complete><pane><focus><>" {
				t.Errorf("asked with %q", args)
			}
		})
	}
}
