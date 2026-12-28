package remote

import (
	"strings"
	"testing"
)

func TestSystemIsNamedForPeople(t *testing.T) {
	for goos, want := range map[string]string{"linux": "Linux (arm64)", "darwin": "macOS (arm64)", "windows": "Windows (arm64)"} {
		if got := (Install{OS: goos, Arch: "arm64"}).System(); got != want {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}

func TestWayOfAProgramOfTheUser(t *testing.T) {
	if way := (&Delivery{Local: true}).Way(); strings.Contains(way, "download") {
		t.Errorf("nothing is downloaded, but it says %q", way)
	}
}
