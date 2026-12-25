package cli

import "testing"

func TestHereThroughSSH(t *testing.T) {
	for _, name := range []string{"DISPLAY", "WAYLAND_DISPLAY", "SSH_TTY"} {
		t.Setenv(name, "")
	}
	t.Setenv("SSH_CONNECTION", "192.0.2.1 1 192.0.2.2 22")
	if h := here(); h.Name == "" || h.Dialog != nil || h.Show != nil {
		t.Errorf("name %q, dialog %t, file manager %t", h.Name, h.Dialog != nil, h.Show != nil)
	}
}
