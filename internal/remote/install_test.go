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
		"path=/h": "path=\x1bh", "path=/h/": `path=C:\h\`,
	} {
		if _, err := parseInstall("host", strings.Replace(good, from, to, 1)); err == nil {
			t.Errorf("%q was accepted", to)
		}
	}
	if v := versionWord("qcrew v1\x1b[2J (x)"); v != "" {
		t.Errorf("version %q", v)
	}
}

// The architectures and the names of Unix shells on Windows are from the tests of herdr
// (src/remote/attach.rs).
func TestParseWindows(t *testing.T) {
	const path = `C:\Users\Jörg O'Neil & Söhne\AppData\Local\Programs\qcrew\bin\qcrew.exe`
	answer := func(arch, path string) string {
		return "os=Windows\narch=" + arch + "\nsum=ok\nstate=none\npath=" + path + "\n"
	}
	for arch, want := range map[string]string{"AMD64": "amd64", "x86_64": "amd64", "ARM64": "arm64"} {
		in, err := parseInstall("host", answer(arch, path))
		if err != nil || in.OS != "windows" || in.Arch != want || in.Path != path {
			t.Errorf("%s: %+v, %v", arch, in, err)
		}
	}
	if _, err := parseInstall("host", answer("x86", path)); err == nil || !strings.Contains(err.Error(), `"x86"`) {
		t.Error(err)
	}
	for _, bad := range []string{"", "/home/x/qcrew", `\qcrew.exe`, `C:qcrew.exe`, `C:\` + strings.Repeat("x", maxWindowsPath)} {
		if _, err := parseInstall("host", answer("AMD64", bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	for system, want := range map[string]bool{
		"MINGW64_NT-10.0-26100": true, "MSYS_NT-10.0": true, "CYGWIN_NT-10.0": true, "FreeBSD": false, "Linux": false,
	} {
		if got := unixOnWindows("os=" + system + "\narch=x86_64\n"); got != want {
			t.Errorf("%s: %v", system, got)
		}
	}
}
