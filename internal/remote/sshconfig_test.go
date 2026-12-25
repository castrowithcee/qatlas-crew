package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// writeConfig puts files below a fresh home, {H} in them stands for it.
func writeConfig(t *testing.T, files map[string]string) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CREW_TEST_DIR", filepath.Join(home, ".ssh"))
	for name, text := range files {
		path := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.ReplaceAll(text, "{H}", home)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestReadSSHConfig(t *testing.T) {
	sep := string(filepath.Separator) // the native form, on Windows C:\Users\...\*.conf
	for name, c := range map[string]struct {
		files map[string]string
		want  []string // name@file below .ssh
		bad   []string // below .ssh
	}{
		"one file": {files: map[string]string{".ssh/config": "# c\r\nHost alpha beta # more\r\n  User x\r\nhost=gamma\nHOST = delta\nMatch host eps\n"},
			want: []string{"alpha@config", "beta@config", "gamma@config", "delta@config"}},
		"patterns and unusable names": {files: map[string]string{".ssh/config": "Host * web-? !no ok -oProxy=x a@b \"two words\" a;b ssh://h\nHost ok\n"},
			want: []string{"ok@config"}},
		"only includes": {files: map[string]string{
			".ssh/config":         "Include conf.d/*.conf ~/.ssh/tilde \"with space/a b\"\nInclude=${CREW_TEST_DIR}/env %d/.ssh/token\nInclude nothing missing/*\n",
			".ssh/conf.d/b.conf":  "Include nested\nHost b\n",
			".ssh/conf.d/a.conf":  "Host a\n",
			".ssh/conf.d/.x.conf": "Host hidden\n",
			".ssh/nested":         "Host nested\n",
			".ssh/tilde":          "Host tilde\n",
			".ssh/with space/a b": "Host spaced\n",
			".ssh/env":            "Host env\n",
			".ssh/token":          "Host token\n",
		}, want: []string{"a@conf.d/a.conf", "nested@nested", "b@conf.d/b.conf", "tilde@tilde", "spaced@with space/a b", "env@env", "token@token"}},
		"native absolute pattern": {files: map[string]string{
			".ssh/config": "Include {H}" + sep + ".ssh" + sep + "d" + sep + "*.conf\n", ".ssh/d/w.conf": "Host w\n",
		}, want: []string{"w@d/w.conf"}},
		"circle": {files: map[string]string{
			".ssh/config": "Include other\nHost a\n", ".ssh/other": "Include config other\nHost b\n",
		}, want: []string{"b@other", "a@config"}},
		"unreadable": {files: map[string]string{
			".ssh/config": "Include dir ${CREW_TEST_UNSET}/x big\nHost a\n", ".ssh/dir/f": "",
			".ssh/big": strings.Repeat("#", maxConfigSize+1),
		}, want: []string{"a@config"}, bad: []string{"dir", "${CREW_TEST_UNSET}/x", "big"}},
		"below other lines": {files: map[string]string{
			".ssh/config": "Host a web-*\n  Include x\nMatch all\nInclude y\nHost *\nInclude z\nHost * !z2\nInclude z2\n",
			".ssh/x":      "Host b a web-1\nHost *\nInclude y\n", ".ssh/y": "Host y web-2\n", ".ssh/z": "Host z\n", ".ssh/z2": "Host z2 z3\n",
		}, want: []string{"a@config", "web-1@x", "web-2@y", "y@y", "z@z", "z3@z2"}},
		"no file": {},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(writeConfig(t, c.files), ".ssh")
			hosts, unread := ReadSSHConfig(DefaultSSHConfig())
			below := func(path string) string {
				return strings.TrimPrefix(filepath.ToSlash(path), filepath.ToSlash(dir)+"/") // includes mix both
			}
			var got, bad []string
			for _, h := range hosts {
				got = append(got, h.Name+"@"+below(h.File))
			}
			for _, p := range unread {
				bad = append(bad, below(p))
			}
			if !slices.Equal(got, c.want) || !slices.Equal(bad, c.bad) {
				t.Errorf("got %q, unread %q", got, bad)
			}
		})
	}
}

func TestIncludeDepthEnds(t *testing.T) {
	files := map[string]string{".ssh/config": "Include f0\n"}
	for i := range maxIncludeDepth + 3 {
		n := strings.Repeat("x", i)
		files[".ssh/f"+string(rune('0'+i%10))+strings.Repeat("_", i/10)] = "Include f" +
			string(rune('0'+(i+1)%10)) + strings.Repeat("_", (i+1)/10) + "\nHost h" + n + "\n"
	}
	writeConfig(t, files)
	hosts, unread := ReadSSHConfig(DefaultSSHConfig())
	if len(hosts) != maxIncludeDepth || len(unread) != 1 {
		t.Errorf("%d hosts, unread %q", len(hosts), unread)
	}
}

func TestConfigArgsKeepWindowsPaths(t *testing.T) {
	got, ok := configArgs(`C:\Users\me\.ssh\*.conf "C:\Program Files\x" a\ b "q\"q" # c`)
	want := []string{`C:\Users\me\.ssh\*.conf`, `C:\Program Files\x`, "a b", `q"q`}
	if !ok || !slices.Equal(got, want) {
		t.Errorf("got %q, %t", got, ok)
	}
	if _, ok := configArgs(`"open`); ok {
		t.Error("an open quote is taken")
	}
}

// ssh resolves every listed name of an invented configuration. ssh takes ~ from
// the account and not from HOME, so the paths are absolute.
func TestSSHResolvesEveryListedName(t *testing.T) {
	program, err := exec.LookPath("ssh")
	if err != nil || runtime.GOOS != "linux" {
		t.Skip("compares with OpenSSH on Linux")
	}
	home := writeConfig(t, map[string]string{
		".ssh/config":         "Include {H}/.ssh/conf.d/*.conf \"{H}/.ssh/with space/c\"\n",
		".ssh/conf.d/a.conf":  "Host a1 a2 *.pattern\n  HostName resolved.invalid\nInclude {H}/.ssh/never\nHost n*\nInclude {H}/.ssh/nested\n",
		".ssh/nested":         "Host nested\n  HostName resolved.invalid\n",
		".ssh/never":          "Host unreachable\n",
		".ssh/with space/c":   "Host=\"spaced\" plain\n  HostName resolved.invalid\n",
		".ssh/conf.d/.h.conf": "Host hidden\n",
	})
	file := filepath.Join(home, ".ssh", "config")
	hosts, unread := ReadSSHConfig(file)
	if len(unread) != 0 {
		t.Fatalf("unread %q", unread)
	}
	var names []string
	for _, h := range hosts {
		names = append(names, h.Name)
		out, err := exec.Command(program, "-G", "-F", file, "--", h.Name).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "\nhostname resolved.invalid\n") {
			t.Errorf("ssh does not resolve %q: %v\n%s", h.Name, err, out)
		}
	}
	if want := []string{"a1", "a2", "nested", "spaced", "plain"}; !slices.Equal(names, want) {
		t.Errorf("listed %q, want %q", names, want)
	}
}
