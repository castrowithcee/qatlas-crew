package agent

import "testing"

func TestProgram(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range c.Kinds() {
		for _, goos := range []string{"linux", "windows"} {
			id, program := c.Program(kind, goos)
			// What is started must be found again in the pane.
			if id != kind || c.byName(program) != kind {
				t.Errorf("%s on %s: %q is started by %q", kind, goos, id, program)
			}
		}
	}
	for name, want := range map[string][2]string{
		"claude-code": {"claude", "claude"}, "cursor": {"cursor", "cursor-agent"}, "kiro": {"kiro", "kiro-cli"}, "bash": {},
	} {
		if id, program := c.Program(name, "linux"); id != want[0] || program != want[1] {
			t.Errorf("%s: %q %q", name, id, program)
		}
	}
}
