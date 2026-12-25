package clipboard

import (
	"strings"
	"testing"
)

func TestReaders(t *testing.T) {
	tests := []struct {
		goos, display, wayland string
		wsl, away              bool
		want                   string
	}{
		{goos: "darwin", want: "env"},
		{goos: "darwin", away: true},
		{goos: "linux"},
		{goos: "linux", display: ":0", want: "xclip xsel"},
		{goos: "linux", display: ":0", wayland: "wayland-0", want: "wl-paste xclip xsel"},
		{goos: "linux", display: ":0", wayland: "wayland-0", away: true},
		{goos: "linux", display: "localhost:10.0", away: true, want: "xclip xsel"},
		{goos: "linux", wsl: true, want: "powershell.exe"},
		{goos: "linux", wsl: true, away: true},
	}
	for _, tt := range tests {
		env := func(name string) string {
			return map[string]string{"DISPLAY": tt.display, "WAYLAND_DISPLAY": tt.wayland}[name]
		}
		var got []string
		for _, c := range readers(tt.goos, tt.wsl, tt.away, env) {
			got = append(got, c[0])
		}
		if s := strings.Join(got, " "); s != tt.want {
			t.Errorf("%+v: got %q", tt, s)
		}
	}
}
