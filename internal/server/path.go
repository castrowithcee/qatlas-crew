package server

import (
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func init() {
	methods[api.MethodPathOf] = handle((*client).pathOf)
}

// The ways a path is written into a pane.
const (
	quoteAgent = iota
	quotePosix
	quoteFish
	quotePowerShell
	quoteCmd
)

// shellQuoting are the rules of the shells by the name of their program.
var shellQuoting = map[string]int{
	"sh": quotePosix, "bash": quotePosix, "zsh": quotePosix, "dash": quotePosix, "ash": quotePosix,
	"ksh": quotePosix, "fish": quoteFish, "pwsh": quotePowerShell, "powershell": quotePowerShell, "cmd": quoteCmd,
}

func (c *client) pathOf(p api.PathAt) (any, error) {
	var folder string
	var err error
	if p.Pane != "" {
		folder, err = c.paneFolder(p)
	} else {
		folder, err = c.fileRoot(p.FilesAt)
	}
	if err != nil {
		return nil, err
	}
	return api.FullPath{Path: filepath.Join(folder, filepath.FromSlash(p.Path))}, nil
}

func (c *client) paneFolder(at api.PathAt) (string, error) {
	p, err := c.find(at.Pane)
	if err != nil {
		return "", err
	}
	return p.folder()
}

// folder is the folder the pane is in now, an error if it is not known.
func (p *pane) folder() (string, error) {
	p.inMu.Lock()
	term := p.term
	p.inMu.Unlock()
	// directory keeps an earlier folder instead of one like this, which must not pass for it.
	if term != nil {
		if dir := term.Dir(); strings.ContainsFunc(dir, unicode.IsControl) {
			return "", invalid("the folder has control characters in its name")
		}
	}
	if dir := p.directory(); validDir(dir) {
		return dir, nil
	}
	return "", invalid("the folder of the pane is not known")
}

// quoting is the rule for what is in front of the pane now.
func (p *pane) quoting() int {
	p.inMu.Lock()
	term := p.term
	p.inMu.Unlock()
	var name string
	if term != nil {
		front, program := lookAtProgram(term, p.s.opts.Agents)
		if front.Agent != "" {
			return quoteAgent
		}
		name = program
	}
	var reports bool // an agent that only reports itself
	p.setInfo(func(i *api.Pane) { reports = i.Agent != "" && !p.tracker.Behind() })
	return quotingOf(name, reports, runtime.GOOS)
}

func quotingOf(program string, agent bool, goos string) int {
	rule, shell := shellQuoting[strings.ToLower(program)]
	switch {
	case shell:
		return rule
	case agent:
		return quoteAgent
	case goos == "windows":
		return quotePowerShell
	}
	return quotePosix
}

// asArgument is path as it is pasted into the pane.
func (p *pane) asArgument(path string) (string, error) {
	if !api.PlainPath(path) {
		return "", invalid("the path has control characters")
	}
	return quotePath(path, p.quoting())
}

func quotePath(path string, rule int) (string, error) {
	switch rule {
	case quoteAgent:
		return inProse(path), nil
	case quoteFish:
		return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(path) + "'", nil
	case quotePowerShell:
		// PowerShell takes typographic quotes for the plain one.
		return "'" + strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’", "‚", "‚‚", "‛", "‛‛").Replace(path) + "'", nil
	case quoteCmd:
		// cmd expands %name% between quotes too, and nothing escapes it there.
		if strings.Contains(path, `"`) || strings.Count(path, "%") > 1 {
			return "", invalid("cmd.exe cannot take this path safely")
		}
		return `"` + path + `"`, nil
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'", nil
}

// inProse is path for an agent, which reads it as text: quotes only show where
// a path with spaces begins and ends.
func inProse(path string) string {
	switch {
	case !strings.ContainsFunc(path, unicode.IsSpace):
	case !strings.Contains(path, `"`):
		return `"` + path + `"`
	case !strings.Contains(path, "'"):
		return "'" + path + "'"
	}
	return path
}
