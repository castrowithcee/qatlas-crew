package remote

import (
	"strings"
	"testing"
)

func TestParseInstall(t *testing.T) {
	good := "os=Darwin\narch=arm64\nsum=ok\nversion=qcrew v1.2.3 (libghostty-vt x)\nsha256=ab\nstate=managed\npath=/h/.local/bin/qcrew\n"
	in, err := parseInstall("host", good)
	want := Install{OS: "darwin", Arch: "arm64", State: Managed, Path: "/h/.local/bin/qcrew", Version: "v1.2.3", SHA256: "ab"}
	if err != nil || in != want {
		t.Fatalf("%+v, %v", in, err)
	}
	for from, to := range map[string]string{
		"os=Darwin": "os=Plan9", "arch=arm64": "arch=mips", "sum=ok": "sum=", "state=managed": "state=x",
		"path=/h": "path=\x1bh", "path=/h/": "path=h/",
	} {
		if _, err := parseInstall("host", strings.Replace(good, from, to, 1)); err == nil {
			t.Errorf("%q was accepted", to)
		}
	}
	if _, err := parseInstall("host", "os=MINGW64_NT\n"); err == nil || !strings.Contains(err.Error(), "Windows") {
		t.Error(err)
	}
	if v := versionWord("qcrew v1\x1b[2J (x)"); v != "" {
		t.Errorf("version %q", v)
	}
}
