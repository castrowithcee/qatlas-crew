package cli

import (
	"bytes"
	"strings"
	"testing"
)

// A hook must never disturb its agent, so the command always exits with 0.
func TestReportAgentNeverFails(t *testing.T) {
	t.Setenv("QCREW_HOME", t.TempDir())
	t.Setenv(envPane, "")
	t.Setenv(envSession, "")
	report := []string{"pane", "report-agent", "--source", "qcrew:claude", "--agent-name", "claude", "--seq", "1"}
	for name, args := range map[string][]string{
		"no pane":        report,
		"no number":      report[:6],
		"unknown flag":   append(report, "--unknown"),
		"unknown state":  append(report, "--state", "done"),
		"session before": append([]string{"--session", "x"}, report...),
	} {
		var out, errOut bytes.Buffer
		if code := RunControl(args, strings.NewReader(""), &out, &errOut); code != 0 || out.Len() != 0 {
			t.Errorf("%s: exit %d, output %q, %q", name, code, out.String(), errOut.String())
		}
	}
	t.Setenv(envPane, "pn_1")
	t.Setenv(envSession, "nobody-serves-this")
	var out, errOut bytes.Buffer
	if code := RunControl(report, strings.NewReader(""), &out, &errOut); code != 0 || out.Len() != 0 || errOut.Len() == 0 {
		t.Errorf("no server: exit %d, output %q, %q", code, out.String(), errOut.String())
	}
}
