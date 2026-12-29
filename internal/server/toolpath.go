package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/sentinel"
)

// npmPrefix is where npm installs with the Node.js of Crew, "" without a home.
func (s *Server) npmPrefix(e integration.Env) string {
	l, err := s.sentinelLayout(e)
	if err != nil || !filepath.IsAbs(l.Tools()) {
		return ""
	}
	return filepath.Join(l.Tools(), "npm")
}

// toolDirs go to the end of PATH, so that they never hide a program of the system: the programs that Crew installed
// with its Node.js, that Node.js, which they need to start, and where the installers of vendors put programs.
func (s *Server) toolDirs(e integration.Env) []string {
	var dirs []string
	if prefix := s.npmPrefix(e); prefix != "" {
		dirs = append(dirs, agent.NPMPrograms(e.GOOS, prefix))
		l, _ := s.sentinelLayout(e)
		if node := sentinel.DownloadedNode(l); node != "" {
			dirs = append(dirs, filepath.Dir(node))
		}
	}
	return append(dirs, agent.InstallerDirs(e.GOOS, e.Home, e.Vars["LOCALAPPDATA"], e.Vars["PROGRAMFILES"])...)
}

// appendDirs adds to the search path those of dirs that it does not have.
func appendDirs(path string, dirs []string) string {
	list := filepath.SplitList(path)
	for _, d := range dirs {
		// A separator in a folder name would split it.
		if !slices.Contains(list, d) && !strings.ContainsRune(d, os.PathListSeparator) {
			list = append(list, d)
		}
	}
	return strings.Join(list, string(os.PathListSeparator))
}

// agentEnv is where the server finds the agents and their files.
func (s *Server) agentEnv() integration.Env {
	e := s.serverEnv()
	e.Vars["PATH"] = appendDirs(e.Vars["PATH"], s.toolDirs(e))
	return e
}

// bashToolPath puts the folders back at the end of PATH before each prompt of bash, whose start files may set PATH
// anew. Other shells have no such hook without a change to files of the user.
const bashToolPath = `case ":$PATH:" in *":$__qcrew_path:"*) ;; *) PATH="$PATH:$__qcrew_path";; esac`

// withToolPath completes PATH in the environment of a terminal.
func (s *Server) withToolPath(env []string) []string {
	dirs := s.toolDirs(s.serverEnv())
	if len(dirs) == 0 {
		return env
	}
	path, prompt := os.Getenv("PATH"), os.Getenv("PROMPT_COMMAND")
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		switch {
		case k == "PATH" || runtime.GOOS == "windows" && strings.EqualFold(k, "PATH"):
			path = v
		case k == "PROMPT_COMMAND":
			prompt = v
		}
	}
	env = append(slices.Clone(env), "PATH="+appendDirs(path, dirs))
	if runtime.GOOS == "windows" {
		return env
	}
	hook := "__qcrew_path='" + strings.ReplaceAll(appendDirs("", dirs), "'", `'\''`) + "'; " + bashToolPath
	switch {
	case strings.Contains(prompt, bashToolPath): // of an outer terminal of Crew
		return env
	case prompt != "":
		hook += "\n" + prompt
	}
	return append(env, "PROMPT_COMMAND="+hook)
}

// resolveProgram finds the program of a command in the folders of toolDirs if it is not in PATH.
func (s *Server) resolveProgram(command []string) []string {
	if strings.ContainsAny(command[0], `/\`) {
		return command
	}
	if _, err := exec.LookPath(command[0]); err == nil {
		return command
	}
	e := s.serverEnv()
	e.Vars["PATH"] = appendDirs("", s.toolDirs(e))
	if path := integration.FindProgram(e, command[0]); path != "" {
		return append([]string{path}, command[1:]...)
	}
	return command
}
