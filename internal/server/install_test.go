package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// fakeProgram writes an executable script.
func fakeProgram(t *testing.T, path, body string) {
	t.Helper()
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err == nil {
		err = os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func installs(c *testClient) map[string]api.AgentInstall {
	var list api.AgentInstalls
	c.must(api.MethodAgentInstallList, nil, &list)
	out := map[string]api.AgentInstall{}
	for _, a := range list.Agents {
		out[a.ID] = a
	}
	return out
}

// installServer has its own home and a PATH with nothing but what the test puts into bin.
func installServer(t *testing.T) (c *testClient, starter *fakeStarter, home, bin string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake programs are shell scripts")
	}
	home, bin = t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	starter = newFake()
	c = serveOn(t, starter, addr, l, nil, func(o *Options) {
		o.Environ = []string{"HOME=" + home, "PATH=" + bin}
	}).connect()
	return c, starter, home, bin
}

func TestAgentInstallRunsOnlyWhatWasAgreedTo(t *testing.T) {
	c, starter, home, bin := installServer(t)
	var made api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{}, &made)
	env := starter.next(t).opts.Env
	if !slices.ContainsFunc(env, func(kv string) bool {
		return strings.HasPrefix(kv, "PATH="+bin+":") && strings.Contains(kv, filepath.Join(home, ".local", "bin"))
	}) {
		t.Errorf("PATH of a terminal: %q", env)
	}

	list := installs(c)
	claude := list["claude"]
	if claude.Found || claude.Command == "" || claude.Source == "" || list["cline"].Command != "" ||
		!list["cline"].NeedsNode {
		t.Fatalf("claude %+v, cline %+v", claude, list["cline"])
	}
	fakeProgram(t, filepath.Join(bin, "node"), "echo v24.0.0")
	fakeProgram(t, filepath.Join(bin, "npm"), "exit 1")
	if got := installs(c)["cline"].Command; got != "npm install -g cline" {
		t.Errorf("with a Node.js of the system: %q", got)
	}

	for _, command := range []string{"", "rm -rf /", claude.Command + " "} {
		p := api.AgentInstallConsent{ID: "claude", Command: command}
		if err := c.call(api.MethodAgentInstallRun, p, nil); err == nil {
			t.Errorf("%q was run", command)
		}
	}
	if len(starter.started) != 0 {
		t.Fatal("something started without a yes to the command")
	}
}

// The program is missing after a failure, then there after a success. The fake starter runs nothing.
func TestAgentInstallReportsTheResult(t *testing.T) {
	c, starter, home, _ := installServer(t)
	claude := installs(c)["claude"]
	for _, want := range []struct {
		code  string
		found bool
	}{{"7", false}, {"0", true}} {
		var run api.AgentInstallRun
		c.must(api.MethodAgentInstallRun, api.AgentInstallConsent{ID: "claude", Command: claude.Command}, &run)
		args := starter.next(t).opts.Command
		if !run.Running || run.Tab == "" || len(args) != 6 || args[4] != claude.Command {
			t.Fatalf("run %+v, command %q", run, args)
		}
		if want.found {
			fakeProgram(t, filepath.Join(home, ".local", "bin", "claude"), "exit 0")
		}
		if err := os.WriteFile(args[5]+".code", []byte(want.code+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		testutil.Wait(deadline, func() bool {
			run = api.AgentInstallRun{}
			c.must(api.MethodAgentInstallRead, api.AgentInstallRef{ID: "claude"}, &run)
			return !run.Running
		})
		if run.Running || run.Found != want.found || (run.Problem == "") != want.found || run.ExitCode == nil {
			t.Errorf("after exit code %s: %+v", want.code, run)
		}
	}
	if a := installs(c)["claude"]; !a.Found || a.Run == nil {
		t.Errorf("claude %+v", a)
	}
}

func TestAgentInstallCommandRunsOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs /bin/sh")
	}
	token := filepath.Join(t.TempDir(), "run")
	if err := os.WriteFile(token, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	shell, err := exec.LookPath("true")
	if err != nil {
		t.Fatal(err)
	}
	args := installCommand("sh", "echo ran; exit 3", token)
	for _, ran := range []bool{true, false} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Env = []string{"SHELL=" + shell, "PATH=/bin:/usr/bin"}
		out, err := cmd.Output()
		if err != nil || strings.Contains(string(out), "\nran\n") != ran {
			t.Errorf("ran %v: %v %q", ran, err, out)
		}
	}
	if code, ok := exitFile(token + ".code"); !ok || code != 3 {
		t.Errorf("exit code %d %v", code, ok)
	}
}
