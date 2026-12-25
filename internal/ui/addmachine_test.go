package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// sshConfig gives the fleet an invented ssh config in a home of its own. It must
// be called before the bubble, which is why it returns the file.
func sshConfig(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".ssh")
	for name, text := range map[string]string{
		"config": "Include work\nHost build one *.lan\n",
		"work":   "Host web-server db\n",
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "config")
}

func openAdd(f *fleet) {
	f.heading("host:")
	f.clickText("+ Add machine")
}

func TestPickAMachineFromTheSSHConfig(t *testing.T) {
	config := sshConfig(t)
	for _, how := range []string{"enter", "click"} {
		inBubble(t, func(t *testing.T) {
			f, h := among(t, "one")
			f.model.side.Setup.SSHConfig = config
			h.in.State, h.in.Version = "managed", "v2"
			openAdd(f)
			f.sees("web-server", true)
			f.sees("already added", true)
			f.sees("~/.ssh/work", true)
			if how == "click" {
				f.snapshot("machines_add_list")
				f.clickText("web-server")
			} else {
				f.typeText("web")
				f.sees("build", false)
				f.send(keys("enter")...)
				f.settle()
			}
			if all := f.saved(); len(all) != 2 || all[1].Target != "web-server" || all[1].Name != "web-server" {
				t.Errorf("%s: saved %v", how, all)
			}
			if !slices.Equal(h.done, []string{"start default"}) {
				t.Errorf("%s: did %q", how, h.done)
			}
		})
	}
}

func TestAddAMachineByHand(t *testing.T) {
	config := sshConfig(t)
	inBubble(t, func(t *testing.T) {
		f, h := among(t, "one")
		f.model.side.Setup.SSHConfig = config
		h.in.State, h.in.Version = "managed", "v2"
		openAdd(f)
		f.clickText("Enter by hand")
		f.clickText("Connect")
		f.sees("is missing", true)
		f.typeText("-oProxyCommand=x")
		f.send(keys("tab", "tab")...)
		f.typeText("70000")
		f.send(keys("enter")...)
		f.settle()
		f.sees("is not a host name or IP", true)
		f.sees("must be a number", true)
		f.snapshot("machines_add_form")
		f.clickText("From your ssh config")
		f.sees("web-server", true)
		f.send(keys("tab")...)
		f.sees("-oProxyCommand", true) // kept
		f.send(keys("esc")...)
		f.clickText("+ Add machine") // the settings are still there
		f.clickText("Enter by hand")
		f.typeText("192.0.2.7")
		f.send(keys("tab")...)
		f.typeText("dev")
		f.send(keys("tab")...)
		f.typeText("2222")
		f.send(keys("tab")...)
		f.typeText("lab")
		f.clickText("Connect")
		if all := f.saved(); len(all) != 2 || all[1].Target != "ssh://dev@192.0.2.7:2222" || all[1].Name != "lab" {
			t.Errorf("saved %v", all)
		}
	})
}

// Without a name to pick the form opens at once and names what it could not read.
func TestAddMachineWithoutNames(t *testing.T) {
	home := filepath.Dir(sshConfig(t))
	config := filepath.Join(home, "empty")
	if err := os.WriteFile(config, []byte("Host *\nInclude "+strings.ReplaceAll(home, `\`, `/`)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{config, filepath.Join(home, "missing"), ""} {
		inBubble(t, func(t *testing.T) {
			f, _ := among(t, "one")
			f.model.side.Setup.SSHConfig = path
			openAdd(f)
			f.sees("Address or IP", true)
			f.sees("Could not read", path == config)
		})
	}
}

func TestTargetOfTheForm(t *testing.T) {
	for _, c := range []struct{ address, user, port, want string }{
		{"host.example", "", "", "ssh://host.example"},
		{"10.0.0.1", "", "22", "ssh://10.0.0.1:22"},
		{"h", `DOM\me@x`, "", "ssh://DOM%5Cme%40x@h"},
		{"2001:db8::1", "me", "", "me@2001:db8::1"},
		{"[::1]", "", "", "::1"},
		{"2001:db8::1", "", "22", ""},
		{"me@h", "", "", ""},
		{"h:22", "", "", ""},
		{"a b", "", "", ""},
		{"h", "me:secret", "", ""},
		{"h", "-x", "", ""},
		{"h", "", "0", ""},
	} {
		f := &machineForm{}
		f.fields = [addFields]renaming{field(c.address), field(c.user), field(c.port)}
		if got, ok := f.target(); got != c.want || ok != (c.want != "") {
			t.Errorf("%q %q %q: %q, %v", c.address, c.user, c.port, got, f.errs)
		}
	}
}
