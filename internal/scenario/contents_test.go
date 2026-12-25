package scenario

import (
	"bytes"
	"compress/flate"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// savedText is what the files of a pane say it showed, "" without one.
func (m *machine) savedText(pane string) string {
	b, err := os.ReadFile(filepath.Join(m.root, "crew", "state", "sessions", "default", "contents", pane+".json"))
	var file struct{ Data struct{ Text []byte } }
	if err != nil || json.Unmarshal(b, &file) != nil {
		return ""
	}
	text, _ := io.ReadAll(flate.NewReader(bytes.NewReader(file.Data.Text)))
	return string(text)
}

// crash ends all processes of the session at once, as a failure of the machine does.
func (m *machine) crash() {
	m.t.Helper()
	m.serverNow()
	for _, pid := range append(m.pids, m.tickPID) {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
	}
	for _, pid := range append(m.pids, m.tickPID) {
		testutil.WaitFor(m.t, deadline, "the end of all processes", func() bool { return !testutil.Alive(pid) })
	}
	m.pids = nil
}

// What a pane shows comes back after a crash of the machine, and leaves the disk with the setting.
func TestContentsSurviveTheMachine(t *testing.T) {
	m := newMachine(t, updateProgram(t, oldVersion))
	// Without a prompt: the system may write that into the middle of the command it echoes.
	m.env = append(m.env, "SHELL=/bin/sh", "PS1=")
	settings := "format: 1\nagent_rules_update: false\n"
	m.write("crew/config.yaml", []byte(settings+"save_contents: true\n"))
	var out string // what the pane last had
	t.Cleanup(func() {
		if t.Failed() {
			log, _ := os.ReadFile(filepath.Join(m.root, "crew", "logs", "default.log"))
			t.Logf("log:\n%s\nthe pane had %q", log, out) // last, as only the end of a long log is easy to read
			m.qcrew(0, "session", "stop")
		}
	})
	m.startServer()
	m.pane = m.openPane("test-tick", filepath.Join(m.root, "tick"))
	started := func() bool { pid, _ := m.ticks(); return pid != 0 && pid != m.tickPID }
	testutil.WaitFor(t, deadline, "the program", started)
	m.tickPID, _ = m.ticks()
	m.wantProgramGoesOn("earlier")
	testutil.WaitFor(t, deadline, "the saved contents", func() bool { return strings.Contains(m.savedText(m.pane), "got [earlier]") })
	m.crash()

	m.startServer()
	// The program has no screen of its own, so its command waits for enter.
	if !testutil.WaitEvery(100*time.Millisecond, deadline, func() bool {
		out = m.qcrew(0, "pane", "read", m.pane, "--source", "history")
		_, after, _ := strings.Cut(out, "got [earlier]")
		return strings.Contains(strings.NewReplacer("\r", "", "\n", "").Replace(after), "test-tick") // it may wrap
	}) {
		t.Fatalf("timed out after %s waiting for the command", deadline)
	}
	if started() {
		t.Error("the program runs by itself")
	}
	m.qcrew(0, "pane", "send", m.pane, "", "--enter")
	testutil.WaitFor(t, deadline, "the new program", started)
	m.tickPID, _ = m.ticks()
	m.wantProgramGoesOn("later")
	out = m.qcrew(0, "pane", "read", m.pane, "--source", "history")
	if before, after, ok := strings.Cut(out, "got [earlier]"); !ok || strings.Contains(before, "later") || !strings.Contains(after, "got [later]") {
		t.Errorf("the pane has %q", out)
	}

	m.write("crew/config.yaml", []byte(settings))
	testutil.WaitFor(t, deadline, "the end of the files", func() bool {
		found, err := filepath.Glob(filepath.Join(m.root, "crew", "state", "sessions", "*", "contents"))
		return err == nil && len(found) == 0
	})
	m.serverNow()
	m.qcrew(0, "session", "stop")
	for _, pid := range append(m.pids, m.tickPID) {
		testutil.WaitFor(t, deadline, "the end of all processes", func() bool { return !testutil.Alive(pid) })
	}
}
