package clipboard

import (
	"strings"
	"testing"
)

func TestTools(t *testing.T) {
	tests := []struct{ goos, env, want string }{
		{"darwin", "", "pbcopy"},
		{"darwin", "SSH_TTY", ""},
		{"windows", "", "clip.exe"},
		{"linux", "", ""},
		{"linux", "DISPLAY", "xclip xsel"},
		{"linux", "DISPLAY WAYLAND_DISPLAY", "wl-copy xclip xsel"},
		{"linux", "DISPLAY SSH_CONNECTION", ""},
	}
	for _, tt := range tests {
		env := func(name string) string {
			if strings.Contains(" "+tt.env+" ", " "+name+" ") {
				return "x"
			}
			return ""
		}
		var got []string
		for _, c := range tools(tt.goos, env) {
			got = append(got, c[0])
		}
		if s := strings.Join(got, " "); s != tt.want {
			t.Errorf("tools(%s, %q) = %q, want %q", tt.goos, tt.env, s, tt.want)
		}
	}
}

func TestEncode(t *testing.T) {
	if got := string(encode("linux", "ü")); got != "ü" {
		t.Errorf("UTF-8: %q", got)
	}
	if got := string(encode("windows", "ü😀")); got != "\xff\xfe\xfc\x00\x3d\xd8\x00\xde" {
		t.Errorf("UTF-16: %q", got)
	}
}
