package remote

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil/sshserver"
)

// spacedFake copies the fake ssh into a folder with a space in its name.
func spacedFake(t *testing.T) string {
	t.Helper()
	from, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer from.Close()
	name := "ssh"
	if runtime.GOOS == "windows" {
		name = "ssh.exe"
	}
	path := filepath.Join(t.TempDir(), "with space", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	to, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(to, from); err != nil {
		t.Fatal(err)
	}
	if err := to.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestChosenSSHIsStarted(t *testing.T) {
	s := fake(t, "echo")
	s.Program = spacedFake(t)
	cmd, err := s.command(context.Background(), false, "x")
	if err != nil || cmd.Path != s.Program {
		t.Fatalf("command: %v, %v", cmd, err)
	}
	login, _, err := s.Login(false)
	if err != nil || login[0] != s.Program {
		t.Fatalf("login: %v, %v", login, err)
	}
	conn, err := s.Connect(context.Background(), session.Default)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
}

func TestMissingChosenSSH(t *testing.T) {
	s := SSH{Target: "dev@example.com", Layout: store.Layout{Root: t.TempDir()}}
	for _, program := range []string{filepath.Join(t.TempDir(), "gone", "ssh"), "ssh", t.TempDir()} {
		s.Program = program
		_, _, loginErr := s.Login(false)
		_, commandErr := s.command(context.Background(), false, "x")
		_, runErr := s.Running(context.Background(), session.Default)
		for _, err := range []error{loginErr, commandErr, runErr, s.Authenticate(context.Background(), nil, io.Discard, io.Discard)} {
			if err == nil || !strings.Contains(err.Error(), "setting ssh_program") {
				t.Errorf("%q: %v", program, err)
			}
		}
	}
}

func TestNoChosenSSHTakesThatOfPath(t *testing.T) {
	s := SSH{Target: "example.com", Layout: store.Layout{Root: t.TempDir()}}
	if name, err := s.program(); err != nil || name != "ssh" {
		t.Errorf("program %q, %v", name, err)
	}
	if got := s.CopyCommand(); got != "ssh -- example.com" {
		t.Errorf("command %q", got)
	}
}

func TestCopyCommandNamesChosenSSH(t *testing.T) {
	s := SSH{Target: "example.com", Program: "/opt/open ssh/ssh"}
	want := "'/opt/open ssh/ssh' -- example.com"
	if runtime.GOOS == "windows" {
		s.Program, want = `C:\Program Files\OpenSSH\ssh.exe`, `& 'C:\Program Files\OpenSSH\ssh.exe' -- example.com`
	}
	if got := s.CopyCommand(); got != want {
		t.Errorf("command %q, want %q", got, want)
	}
	err := &Error{Target: s.Target, Program: s.Program, Kind: ErrHostKeyUnknown}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q", err)
	}
}

// A shared connection that another ssh has opened must not be used after the choice has changed.
func TestSharedConnectionPerSSH(t *testing.T) {
	s := SSH{Target: "example.com", Layout: store.Layout{Root: "/q"}, Managed: true}
	if !s.Shares() {
		t.Skip("no shared connection here")
	}
	paths := []string{s.controlPath()}
	for _, program := range []string{"/usr/bin/ssh", "/opt/ssh"} {
		s.Program = program
		paths = append(paths, s.controlPath())
		s.Config = "/home/x/conf"
		paths = append(paths, s.controlPath())
		s.Config = ""
	}
	slices.Sort(paths)
	if len(slices.Compact(paths)) != 5 {
		t.Errorf("sockets are shared: %v", paths)
	}
}

func TestCandidates(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("paths of unix")
	}
	env := map[string]string{"PATH": "relative" + string(os.PathListSeparator) + "/own/bin"}
	got := candidates("linux", func(k string) string { return env[k] })
	if got[0] != "/usr/bin/ssh" || got[len(got)-1] != "/own/bin/ssh" || slices.Contains(got, "relative/ssh") {
		t.Errorf("candidates %v", got)
	}
}

// installed are the programs a connection is tried with. On Windows both must be there.
func installed(t *testing.T) []string {
	t.Helper()
	if runtime.GOOS != "windows" {
		for _, p := range FindPrograms(context.Background()) {
			return []string{p.Path}
		}
		t.Skip("no ssh installed")
	}
	return []string{filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Git", "usr", "bin", "ssh.exe")}
}

// A real ssh, chosen by its path, logs in with a key from a file and runs a command.
func TestInstalledSSHConnects(t *testing.T) {
	programs := installed(t)
	found := FindPrograms(context.Background())
	for _, program := range programs {
		if !slices.ContainsFunc(found, func(p Program) bool { return strings.EqualFold(p.Path, program) }) {
			t.Fatalf("%s is not found among %v", program, found)
		}
		server := sshserver.Start(t, sshserver.Options{})
		s := SSH{Target: sshserver.Target, Config: server.ClientConfig(t), Layout: store.Layout{Root: t.TempDir()}, Program: program}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd, err := s.command(ctx, false, "hello")
		if err != nil {
			t.Fatal(err)
		}
		var said head
		cmd.Stderr = &said
		background(cmd)
		out, err := cmd.Output()
		if err != nil || string(out) != "ran hello\n" {
			t.Fatalf("%s: %q, %v\n%s", program, out, err, said.String())
		}
		if got := server.Commands(); !slices.Equal(got, []string{"hello"}) || server.Attempts() == 0 {
			t.Errorf("%s: the server got %v after %d attempts", program, got, server.Attempts())
		}
	}
}
