package agent

import (
	"path/filepath"
	"strings"
)

// NodeAt is a Node.js that runs, empty if there is none.
type NodeAt struct{ Path, Version string }

// Machine is what decides how a way runs on a machine.
type Machine struct {
	GOOS   string
	System NodeAt // the Node.js in PATH
	NPM    bool   // npm is in PATH
	Winget bool
	Own    NodeAt // the Node.js that Crew downloaded
	Prefix string // the folder of the programs installed with Own
}

// Plan is what installing by a way runs, or why nothing can.
type Plan struct {
	Command string // exactly what the shell runs
	Shell   string
	Blocked string
	// NeedsNode says that downloading Node.js would unblock the way.
	NeedsNode bool
}

// Plan returns what w runs on m. A Node.js in PATH that is recent enough comes
// first, then the one of Crew, whose programs go into the folder of Crew.
func (w Way) Plan(m Machine) Plan {
	p := Plan{Command: w.Command, Shell: w.Shell}
	switch {
	case w.Command == "":
		p.Blocked = "there is no official installer for this system, see the guide"
	case w.Runtime == "winget" && !m.Winget:
		p.Command, p.Blocked = "", "winget is missing"
	case w.Runtime != "node", recentNode(m.System, w.MinVersion) && (w.Package == "" || m.NPM):
	case recentNode(m.Own, w.MinVersion):
		p.Command = w.withNode(m)
	default:
		need := "Node.js"
		if w.MinVersion != "" {
			need += " " + w.MinVersion + " or newer"
		}
		if w.Package != "" {
			need += " with npm"
		}
		p.Command, p.NeedsNode, p.Blocked = "", true, "needs "+need+", which is not in PATH"
	}
	return p
}

func recentNode(n NodeAt, min string) bool {
	return n.Path != "" && compareVersions(strings.TrimPrefix(n.Version, "v"), min) >= 0
}

// withNode runs the command with the Node.js of Crew in PATH and npm installing
// into the folder of Crew.
func (w Way) withNode(m Machine) string {
	dir := filepath.Dir(m.Own.Path)
	if w.Shell != "powershell" {
		return "export PATH=" + shQuote(dir) + `:"$PATH" npm_config_prefix=` + shQuote(m.Prefix) + "; " + w.Command
	}
	command := w.Command
	if rest, ok := strings.CutPrefix(command, "npm "); ok {
		command = "npm.cmd " + rest // the execution policy may refuse npm.ps1
	}
	return "$env:Path = " + psQuote(dir+";") + " + $env:Path; $env:npm_config_prefix = " + psQuote(m.Prefix) +
		"; " + command
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func psQuote(s string) string {
	return "'" + strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’", "‚", "‚‚", "‛", "‛‛").Replace(s) + "'"
}

// NPMPrograms is the folder of the programs that npm installs into prefix.
func NPMPrograms(goos, prefix string) string {
	if goos == "windows" {
		return prefix
	}
	return filepath.Join(prefix, "bin")
}

// InstallerDirs are the folders into which the installers of the vendors put
// their programs, and which need not be in the PATH of a running server. Read
// from the installers that the ways in this package name.
func InstallerDirs(goos, home, localAppData, programFiles string) []string {
	var out []string
	add := func(base string, names ...string) {
		if base == "" {
			return
		}
		for _, n := range names {
			out = append(out, filepath.Join(base, filepath.FromSlash(n)))
		}
	}
	add(home, ".local/bin", ".opencode/bin", ".amp/bin", ".grok/bin", ".kimi-code/bin", ".pi/agent/bin")
	if goos != "windows" {
		return out
	}
	add(home, "bin")
	add(localAppData, "agy/bin", "cursor-agent", "devin/cli/bin", "hermes/bin", "maki", "omp", "qwen-code/bin",
		"Programs/OpenAI/Codex/bin", "Programs/muse", "Microsoft/WinGet/Links")
	add(programFiles, "Kiro-Cli")
	return out
}

var agentNames = map[string]string{
	"agy": "Antigravity CLI", "amp": "Amp", "claude": "Claude Code", "cline": "Cline", "codex": "Codex",
	"copilot": "GitHub Copilot CLI", "cursor": "Cursor Agent", "devin": "Devin CLI", "droid": "Droid",
	"gemini": "Gemini CLI", "grok": "Grok CLI", "hermes": "Hermes Agent", "kilo": "Kilo Code", "kimi": "Kimi Code",
	"kiro": "Kiro CLI", "letta": "Letta Code", "maki": "Maki", "mastracode": "MastraCode", "muse": "Muse Code",
	"omp": "OMP", "opencode": "OpenCode", "pi": "Pi", "qodercli": "Qoder CLI", "qwen": "Qwen Code",
}

// DisplayName is the name of the agent with the id, the id if there is none.
func DisplayName(id string) string {
	if name := agentNames[id]; name != "" {
		return name
	}
	return id
}
