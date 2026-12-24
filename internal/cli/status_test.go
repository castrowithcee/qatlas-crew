package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func decoded[T any](t *testing.T, out string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return v
}

func statusOf(t *testing.T, args ...string) map[string]any {
	t.Helper()
	out, _ := ctl(t, "", 0, append(append([]string{"status"}, args...), "--output", "json")...)
	return decoded[map[string]any](t, out)
}

func expectFields(t *testing.T, got map[string]any, want map[string]any) {
	t.Helper()
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v in %v", k, got[k], v, got)
		}
	}
}

func cleanEnv(t *testing.T) store.Layout {
	t.Helper()
	l := newHome(t)
	for _, v := range []string{envSession, envPane} {
		t.Setenv(v, "")
	}
	return l
}

func TestStatus(t *testing.T) {
	l := cleanEnv(t)
	expectFields(t, statusOf(t), map[string]any{"server_status": serverNotRunning, "server_compatible": nil,
		"server_restart_needed": false, "client_version": buildinfo.Version})
	if s, err := session.List(l); err != nil || len(s) != 0 {
		t.Fatalf("status made a session: %v, %v", s, err)
	}
	if out, _ := ctl(t, "", 0, "status", "client"); !strings.Contains(out, buildinfo.Version) {
		t.Error(out)
	}

	startSession(t, l, "default")
	t.Cleanup(func() { qcrew(t, 0, "stop", "default") })
	got := statusOf(t, "server")
	expectFields(t, got, map[string]any{"status": serverRunning, "version": buildinfo.Version, "compatible": true,
		"restart_needed": false, "binary_stale": false, "hint": ""})
	if got["socket"] == "" || got["protocol"] == nil {
		t.Error(got)
	}
	if out := qcrew(t, 0, "list", "--output", "json"); !strings.Contains(out, `"name":"default"`) ||
		!strings.Contains(out, `"state":"running"`) {
		t.Error(out)
	}
}

func TestStatusOfAnOlderServer(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for kind, want := range map[string]map[string]any{
		"version":  {"compatible": true, "binary_stale": true, "restart_needed": false, "version": "v0.0.1"},
		"protocol": {"compatible": false, "binary_stale": nil, "restart_needed": true, "version": nil},
	} {
		t.Run(kind, func(t *testing.T) {
			cleanEnv(t)
			cmd := exec.Command(exe, "test-foreign-server", kind)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			ended := make(chan struct{})
			go func() { _ = cmd.Wait(); close(ended) }()
			t.Cleanup(func() { _ = cmd.Process.Kill(); <-ended })
			var got map[string]any
			testutil.WaitFor(t, deadline, "the other server", func() bool {
				// It fails while the server holds its lock and does not listen yet.
				var out, errb strings.Builder
				if RunControl([]string{"status", "server", "--output", "json"}, strings.NewReader(""), &out, &errb) != 0 {
					return false
				}
				got = decoded[map[string]any](t, out.String())
				return got["status"] == serverRunning
			})
			expectFields(t, got, want)
			if hint, _ := got["hint"].(string); !strings.Contains(hint, "qcrew session restart default") {
				t.Error(got)
			}
		})
	}
}

func TestConfigCommands(t *testing.T) {
	l := cleanEnv(t)
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(l.ConfigFile(), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if out, _ := ctl(t, "", 0, "config", "check"); out != "config: ok\n" {
		t.Error(out)
	}
	ctl(t, "", 1, "config", "reload") // no server
	const own = "format: 1\nagent_rules_update: false\nkeys:\n  zoom: prefix+y\nnope: 1\n"
	write(own)
	if out, _ := ctl(t, "", 1, "config", "check"); !strings.Contains(out, "issues found\nconfig.yaml:5: ") {
		t.Error(out)
	}
	out, _ := ctl(t, "", 1, "config", "check", "--output", "json")
	if got := decoded[map[string][]string](t, out); len(got["problems"]) != 1 {
		t.Error(out)
	}

	startSession(t, l, "default")
	t.Cleanup(func() { qcrew(t, 0, "stop", "default") })
	if out, _ := ctl(t, "", 1, "config", "reload"); !strings.Contains(out, "config.yaml:5: ") {
		t.Error(out)
	}
	if out, _ := ctl(t, "", 0, "config", "reset-keys"); !strings.Contains(out, "Created backup: ") {
		t.Error(out)
	}
	if data, _ := os.ReadFile(l.ConfigFile()); string(data) != "format: 1\nagent_rules_update: false\nnope: 1\n" {
		t.Errorf("%q", data)
	}
	backups, _ := filepath.Glob(l.ConfigFile() + ".bak-keys-*")
	if len(backups) != 1 {
		t.Fatal(backups)
	}
	write("format: 1\nagent_rules_update: false\n")
	if out, _ := ctl(t, "", 0, "config", "reload"); out != "config: ok\n" {
		t.Error(out)
	}
	if out, _ := ctl(t, "", 0, "config", "defaults"); !strings.HasPrefix(out, "format: 1\n") {
		t.Error(out)
	}
}

func TestRuleCommands(t *testing.T) {
	l := cleanEnv(t)
	startSession(t, l, "default")
	t.Cleanup(func() { qcrew(t, 0, "stop", "default") })
	claude := func(command string) map[string]any {
		t.Helper()
		out, _ := ctl(t, "", 0, "agent", command, "--output", "json")
		for _, r := range decoded[[]map[string]any](t, out) {
			if r["agent"] == "claude" {
				return r
			}
		}
		t.Fatal(out)
		return nil
	}
	expectFields(t, claude("rules"), map[string]any{"source": "bundled"})
	if err := os.MkdirAll(l.AgentRules(), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(l.AgentRules(), "claude.toml")
	if err := os.WriteFile(path, []byte("id = \"claude\"\n[[rules]]\nid = \"mine\"\nstate = \"blocked\"\ncontains = [\"stop\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	expectFields(t, claude("rules"), map[string]any{"source": "bundled"})
	expectFields(t, claude("reload-rules"), map[string]any{"source": "override", "path": path})
}
