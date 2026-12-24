package agent

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// The way from a program to an agent follows herdr (src/detect/mod.rs,
// Apache-2.0, see THIRD_PARTY_NOTICES.md). Every agent takes the same way: what
// differs between them is data in the tables below and in the rule files.

// moreNames maps program names that no rule file lists to an agent. omp and
// mastracode have no rules at all: they are known, but always idle on screen.
var moreNames = map[string]string{
	"omp": "omp", "mastracode": "mastracode", "mastra-code": "mastracode", "mastra code": "mastracode",
	".cline": "cline", "opencode2": "opencode",
}

// versionedNames are agents whose program carries its version in its name.
var versionedNames = []struct {
	name  *regexp.Regexp
	agent string
}{
	{regexp.MustCompile(`^muse-bin-[0-9]`), "muse"},
}

// packageScripts are the entry points of agents whose file name says nothing.
// A path matches by its last elements, * stands for any one.
var packageScripts = []struct{ path, agent string }{
	{"node_modules/@anthropic-ai/claude-code/cli.js", "claude"},
	{"node_modules/@google/gemini-cli/dist/index.js", "gemini"},
	{"node_modules/@earendil-works/pi-coding-agent/dist/cli.js", "pi"},
	{"node_modules/@earendil-works/pi-coding-agent/dist/bundle/cli.js", "pi"},
	{"node_modules/@oh-my-pi/pi-coding-agent/dist/cli.js", "omp"},
	{"node_modules/@moonshot-ai/kimi-code/dist/main.mjs", "kimi"},
	{"node_modules/@qwen-code/qwen-code/dist/index.js", "qwen"},
	{"node_modules/mastracode/dist/cli.js", "mastracode"},
	{"node_modules/@letta-ai/letta-code/letta.js", "letta"},
	{"cursor-agent/versions/*/index.js", "cursor"},
}

// Identify names the agent among the programs of a foreground job, "" if there
// is none. The leader comes first and wins.
func (c *Catalog) Identify(job ...pty.Process) string {
	id, _ := c.find(job...)
	return id
}

func (c *Catalog) find(job ...pty.Process) (string, pty.ProcessID) {
	for _, p := range job {
		if id := c.identify(p); id != "" {
			return id, p.ID
		}
	}
	return "", pty.ProcessID{}
}

func (c *Catalog) identify(p pty.Process) string {
	if id := c.byArgs(wrapperKind(p.Name), p.Args); id != "" {
		return id
	}
	if id := c.byName(p.Name); id != "" {
		return id
	}
	if len(p.Args) > 0 {
		return c.byPath(p.Args[0])
	}
	return ""
}

// byName finds the agent for a program name or path. It also takes the names
// agents report for themselves.
func (c *Catalog) byName(name string) string {
	name = programName(name)
	if l, ok := c.Lookup(name); ok {
		return l.Manifest.ID
	}
	if id := moreNames[name]; id != "" {
		return id
	}
	for _, v := range versionedNames {
		if v.name.MatchString(name) {
			return v.agent
		}
	}
	return ""
}

func (c *Catalog) byPath(path string) string {
	path = strings.Trim(path, `"'`)
	if path == "" || path[0] == '-' {
		return ""
	}
	if id := c.byName(path); id != "" {
		return id
	}
	parts := strings.FieldsFunc(path, isSlash)
	for _, s := range packageScripts {
		if endsWith(parts, strings.Split(s.path, "/")) {
			return s.agent
		}
	}
	// A link such as "agent" can lead to a program with a telling name. A
	// network path is not followed, it could block.
	if filepath.IsAbs(path) && !strings.HasPrefix(path, `\\`) {
		if target, err := filepath.EvalSymlinks(path); err == nil {
			return c.byName(target)
		}
	}
	return ""
}

func isSlash(r rune) bool { return r == '/' || r == '\\' }

func endsWith(parts, want []string) bool {
	if len(parts) < len(want) {
		return false
	}
	return slices.EqualFunc(parts[len(parts)-len(want):], want, func(part, w string) bool {
		return w == "*" || strings.EqualFold(part, w)
	})
}

// programName reduces a path to the lower case name of its program. Both kinds
// of slashes separate on every system.
func programName(path string) string {
	path = strings.TrimRight(path, `/\`)
	name := strings.ToLower(strings.TrimSpace(path[strings.LastIndexFunc(path, isSlash)+1:]))
	for _, ext := range []string{".exe", ".cmd", ".bat", ".ps1", ".js"} {
		if s, ok := strings.CutSuffix(name, ext); ok {
			return s
		}
	}
	return name
}

var python = regexp.MustCompile(`^python([0-9]+(\.[0-9]+)*)?$`)

// wrapperKind says how the arguments of a program that runs other programs or
// scripts are read, "" for any other program.
func wrapperKind(name string) string {
	switch name = programName(name); name {
	case "node", "bun", "cmd":
		return name
	case "powershell", "pwsh":
		return "powershell"
	case "sh", "bash", "zsh", "fish", "dash", "ksh":
		return "sh"
	}
	if python.MatchString(name) {
		return "python"
	}
	return ""
}

// byArgs finds the agent that a wrapper runs.
func (c *Catalog) byArgs(kind string, args []string) string {
	if kind == "" || len(args) < 2 {
		return ""
	}
	args = args[1:]
	switch kind {
	case "node", "bun":
		return c.byPath(scriptArg(args, "-e", "--eval", "-p", "--print"))
	case "python":
		return c.byPath(scriptArg(args, "-c", "-m"))
	case "sh":
		return c.byPath(scriptArg(args, "-c"))
	case "cmd":
		return c.byPath(cmdArg(args))
	default:
		return c.byPath(powershellArg(args))
	}
}

// valueFlags are options of the wrappers whose value is an argument of its own.
var valueFlags = []string{
	"-r", "--require", "--loader", "--import", "--experimental-loader", "--inspect-port", "-W", "-X", "-S", "-L", "-o",
}

// scriptArg returns the script among the arguments, "" if one of the inline
// flags takes its place.
func scriptArg(args []string, inline ...string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return at(args, i+1)
		case slices.ContainsFunc(inline, func(f string) bool { return isFlag(a, f) }):
			return ""
		case slices.Contains(valueFlags, a):
			i++
		case !strings.HasPrefix(a, "-"):
			return a
		}
	}
	return ""
}

// isFlag also recognizes a flag with its value attached.
func isFlag(arg, flag string) bool {
	if strings.HasPrefix(flag, "--") {
		return arg == flag || strings.HasPrefix(arg, flag+"=")
	}
	return strings.HasPrefix(arg, flag)
}

func cmdArg(args []string) string {
	for i, a := range args {
		switch strings.ToLower(strings.Trim(a, `"`)) {
		case "/c", "/k":
			return commandText(at(args, i+1))
		}
	}
	return ""
}

func powershellArg(args []string) string {
	for i := 0; i < len(args); i++ {
		switch flag := strings.ToLower(strings.Trim(args[i], `"`)); flag {
		case "-file", "-f", "/file":
			return at(args, i+1)
		case "-command", "-c", "/command", "/c":
			return commandText(at(args, i+1))
		case "-encodedcommand", "-enc", "/encodedcommand", "/enc":
			return ""
		case "-configurationname", "-executionpolicy", "-outputformat", "-psconsolefile", "-version",
			"-windowstyle", "-workingdirectory":
			i++
		default:
			if !strings.HasPrefix(flag, "-") && !strings.HasPrefix(flag, "/") {
				return args[i]
			}
		}
	}
	return ""
}

func at(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// commandText returns the program that a command line of cmd or PowerShell
// starts.
func commandText(s string) string {
	for {
		s = strings.TrimSpace(s)
		if s == "" {
			return ""
		}
		var word string
		if q := s[0]; q == '"' || q == '\'' {
			word, s, _ = strings.Cut(s[1:], string(q))
		} else if i := strings.IndexAny(s, " \t\r\n"); i >= 0 {
			word, s = s[:i], s[i:]
		} else {
			word, s = s, ""
		}
		if word != "&" && word != "." && !strings.EqualFold(word, "call") {
			return word
		}
	}
}

// IdleShell reports whether p is a shell that waits at its prompt, as far as
// its arguments tell.
func IdleShell(p pty.Process) bool {
	switch wrapperKind(p.Name) {
	case "sh":
		return !slices.ContainsFunc(p.Args[min(1, len(p.Args)):], func(a string) bool {
			return !strings.HasPrefix(a, "-") || a == "-c"
		})
	case "cmd":
		return cmdArg(p.Args) == ""
	case "powershell":
		return powershellArg(p.Args[min(1, len(p.Args)):]) == ""
	}
	switch programName(p.Name) {
	case "nu", "elvish", "xonsh", "tcsh", "csh":
		return len(p.Args) <= 1
	}
	return false
}
