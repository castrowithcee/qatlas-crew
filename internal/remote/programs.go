package remote

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// versionTimeout bounds one program that is asked for its version.
	versionTimeout = 3 * time.Second
	maxVersion     = 60
)

// CheckProgram says why the chosen ssh cannot be started. qcrew never takes another one instead.
func CheckProgram(path string) error {
	var err error
	if !filepath.IsAbs(path) || !plain(path) {
		err = errors.New("it is not an absolute path")
	} else {
		var info os.FileInfo
		if info, err = os.Stat(path); err == nil && !executable(info) {
			err = errors.New("it is not a program")
		}
	}
	if err == nil {
		return nil
	}
	return fmt.Errorf("cannot start the ssh %q that the setting ssh_program names: %w. Choose another one in the settings under Terminal",
		path, err)
}

func executable(info os.FileInfo) bool {
	return info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0o111 != 0)
}

// Program is an installed ssh.
type Program struct {
	Path    string
	Version string // as it tells it, such as OpenSSH_9.6p1
	Note    string // what to know before choosing it, "" for nothing
}

// FindPrograms lists the OpenSSH programs installed on this machine, with their versions. It runs each with -V, so it
// can take a while.
func FindPrograms(ctx context.Context) []Program {
	var files []os.FileInfo
	var found []Program
	for _, path := range candidates(runtime.GOOS, os.Getenv) {
		info, err := os.Stat(path)
		if err != nil || !executable(info) || slices.ContainsFunc(files, func(f os.FileInfo) bool { return os.SameFile(f, info) }) {
			continue
		}
		files = append(files, info)
		found = append(found, Program{Path: path, Note: programNote(runtime.GOOS, path)})
	}
	var wait sync.WaitGroup
	for i := range found {
		wait.Go(func() { found[i].Version = version(ctx, found[i].Path) })
	}
	wait.Wait()
	return slices.DeleteFunc(found, func(p Program) bool { return p.Version == "" })
}

// candidates are the places where an ssh can be: those of known installations first, then PATH.
func candidates(goos string, env func(string) string) []string {
	var out []string
	name := "ssh"
	dirs := filepath.SplitList(env("PATH"))
	if goos != "windows" {
		out = []string{"/usr/bin/ssh", "/usr/local/bin/ssh", "/opt/homebrew/bin/ssh", "/usr/local/opt/openssh/bin/ssh",
			"/opt/local/bin/ssh"}
	} else {
		name = "ssh.exe"
		add := func(root string, parts ...string) {
			if root != "" {
				out = append(out, filepath.Join(append([]string{root}, parts...)...))
			}
		}
		add(env("SystemRoot"), "System32", "OpenSSH", name)
		for _, root := range []string{env("ProgramFiles"), env("ProgramFiles(x86)")} {
			add(root, "Git", "usr", "bin", name)
			add(root, "OpenSSH", name)
			add(root, "OpenSSH-Win64", name)
		}
		add(env("LocalAppData"), "Programs", "Git", "usr", "bin", name)
		// Git installed elsewhere: its cmd folder is in PATH, its ssh is not.
		for _, dir := range dirs {
			if filepath.IsAbs(dir) && isFile(filepath.Join(dir, "git.exe")) {
				add(filepath.Dir(filepath.Clean(dir)), "usr", "bin", name)
			}
		}
	}
	for _, dir := range dirs {
		if filepath.IsAbs(dir) {
			out = append(out, filepath.Join(dir, name))
		}
	}
	return out
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func programNote(goos, path string) string {
	if goos != "windows" {
		return ""
	}
	dir := filepath.Dir(path)
	root := filepath.Dir(filepath.Dir(dir))
	switch {
	case strings.EqualFold(filepath.Base(dir), "OpenSSH") && strings.EqualFold(filepath.Base(filepath.Dir(dir)), "System32"):
		return "Built into Windows"
	case strings.EqualFold(filepath.Base(filepath.Dir(dir)), "usr") && isFile(filepath.Join(root, "cmd", "git.exe")):
		return "Git for Windows. It cannot use the SSH agent service of Windows"
	}
	return ""
}

// version is what the program at path says it is, "" if it is no OpenSSH.
func version(ctx context.Context, path string) string {
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	var said head
	cmd := exec.CommandContext(ctx, path, "-V")
	cmd.Stdout, cmd.Stderr = &said, &said
	cmd.WaitDelay = pipeGrace
	background(cmd)
	if cmd.Run() != nil {
		return ""
	}
	for line := range strings.Lines(said.String()) {
		if word, _, _ := strings.Cut(strings.TrimSpace(line), ","); strings.HasPrefix(word, "OpenSSH") {
			word = Clean(word)
			return word[:min(len(word), maxVersion)]
		}
	}
	return ""
}
