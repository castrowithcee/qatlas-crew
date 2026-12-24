package cli

import (
	"strings"
	"testing"
)

func TestControlMetadataAndGet(t *testing.T) {
	_, ids, _ := startAnswering(t, "default")
	t.Setenv(envPane, ids["pane"])
	t.Setenv(envSession, "default")

	ctl(t, "", 0, "pane", "report-metadata", "--source", "ci", "--title", "deploy", "--token", "build=ok",
		"--state-label", "working=busy")
	ctl(t, "", 0, "space", "report-metadata", "w1", "--source", "ci", "--token", "pr=7")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"pane", "current"}, `"tokens":"build=ok"`},
		{[]string{"pane", "get", "w1:p1"}, `"reported_title":"deploy"`},
		{[]string{"space", "get"}, `"tokens":"pr=7"`},
		{[]string{"tab", "get", "w1:t1"}, `"short":"w1:t1"`},
	} {
		out, _ := ctl(t, "", 0, append(c.args, "--output", "json")...)
		if !strings.Contains(strings.ReplaceAll(out, " ", ""), c.want) {
			t.Errorf("%v: %s lacks %s", c.args, out, c.want)
		}
	}
	ctl(t, "", 0, "pane", "report-metadata", "--source", "ci", "--clear-token", "build", "--clear-title")
	ctl(t, "", 2, "pane", "report-metadata", "--source", "ci", "--token", "build")
	ctl(t, "", 2, "pane", "report-metadata", "--source", "ci", "--token", "a=1", "--clear-token", "a")
	ctl(t, "", 1, "pane", "get", "w1:p9")

	ctl(t, "", 0, "space", "create", "--name", "second")
	ctl(t, "", 0, "space", "move-block", "w2", "--before", "w1")
	if out, _ := ctl(t, "", 0, "space", "get", "w1", "--output", "json"); !strings.Contains(out, "second") {
		t.Errorf("not moved: %s", out)
	}
	ctl(t, "", 0, "pane", "input", "--right-click", "pane")
	ctl(t, "", 2, "pane", "input", "--right-click", "both")
	ctl(t, "", 0, "pane", "clear-agent-authority")
	ctl(t, "", 0, "pane", "release-agent", "--source", "qcrew:claude", "--agent-name", "claude")
}
