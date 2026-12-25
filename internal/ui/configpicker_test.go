package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Typing and tab find the file, enter or a click take it, and a name picked from
// it is saved with it, beside the machine of the same name.
func TestPickAnotherSSHConfig(t *testing.T) {
	config := sshConfig(t)
	home := filepath.Dir(filepath.Dir(config))
	other := filepath.Join(home, "clients", "acme.conf")
	if err := os.MkdirAll(filepath.Dir(other), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("Host one build\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, how := range []string{"enter", "click"} {
		inBubble(t, func(t *testing.T) {
			f, h := among(t, "one")
			f.model.side.Setup.SSHConfig = config
			h.in.State, h.in.Version = "managed", "v2"
			openAdd(f)
			f.clickText("Other file")
			f.sees("work", true)
			for range len("~/.ssh/") {
				f.send(keys("backspace")...)
			}
			f.typeText("~/cl")
			f.send(keys("tab")...)
			f.sees("acme.conf", true)
			if how == "click" {
				f.clickText("acme.conf")
			} else {
				f.typeText("ac")
				f.send(keys("tab")...)
				f.sees("~/clients/acme.conf", true)
				f.send(keys("enter")...)
				f.settle()
			}
			f.sees("already added", false) // "one" of the usual file is another machine
			f.clickText("Other file")
			f.sees("~/clients/", true) // it starts in the folder of the file
			f.send(keys("esc")...)
			f.clickText("build")
			want := []string{"build " + other}
			if all := f.saved(); len(all) != 2 || all[1].SSHConfig != other || !slices.Contains(h.configs, want[0]) {
				t.Errorf("%s: saved %v, reached %q", how, all, h.configs)
			}
			f.pass(2 * time.Second)
			f.sees("build · ~/clients/acme.conf", true) // on the page
		})
	}
}
