//go:build unix

package clipboard

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const (
	deadline = 30 * time.Second
	printPNG = `printf '\211PNG\r\n\032\nrest-of-image'`
)

// fakeTools puts scripts into PATH in place of every tool that reads a clipboard.
// Those that scripts lacks fail.
func fakeTools(t *testing.T, scripts map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"wl-paste", "xclip", "powershell.exe", "osascript"} {
		script, ok := scripts[name]
		if !ok {
			script = "exit 1"
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return dir
}

func environment(set string) func(string) string {
	return func(name string) string {
		for _, entry := range strings.Fields(set) {
			if value, ok := strings.CutPrefix(entry, name+"="); ok {
				return value
			}
		}
		return ""
	}
}

// Two of the cases follow herdr (src/platform/linux.rs,
// read_clipboard_image_rejects_*).
func TestReadLinux(t *testing.T) {
	const x11, wayland = "DISPLAY=:0", "DISPLAY=:0 WAYLAND_DISPLAY=wayland-0"
	offers := func(types, read string) string {
		return `case "$*" in *TARGETS* | *--list-types*) printf '` + types + `' ;; *image/*) ` + read + ` ;; esac`
	}
	for name, c := range map[string]struct {
		scripts   map[string]string
		env       string
		wsl, away bool
		want      error
	}{
		"xclip":            {map[string]string{"xclip": offers(`TARGETS\nimage/png\n`, printPNG)}, x11, false, false, nil},
		"wl-paste":         {map[string]string{"wl-paste": offers(`image/png\n`, printPNG)}, wayland, false, false, nil},
		"through xwayland": {map[string]string{"xclip": offers(`image/png\n`, printPNG)}, wayland, false, false, nil},
		"the type wrong":   {map[string]string{"xclip": offers(`image/jpeg\n`, printPNG)}, x11, false, false, nil},
		"windows":          {map[string]string{"powershell.exe": printPNG}, "", true, false, nil},
		"forwarded":        {map[string]string{"xclip": offers(`image/png\n`, printPNG)}, "DISPLAY=localhost:10.0", false, true, nil},
		"only text":        {map[string]string{"xclip": offers(`UTF8_STRING\n`, printPNG)}, x11, false, false, ErrNoImage},
		"text as an image": {map[string]string{"xclip": "printf 'image/png # Tasks'"}, x11, false, false, ErrNoImage},
		"wayland fails":    {map[string]string{"xclip": "printf 'image/png # Tasks'"}, wayland, false, false, ErrNoImage},
		"no display":       {map[string]string{"xclip": offers(`image/png\n`, printPNG)}, "", false, false, ErrNoImage},
		"display there":    {map[string]string{"xclip": offers(`image/png\n`, printPNG), "wl-paste": offers(`image/png\n`, printPNG)}, wayland, false, true, ErrNoImage},
		"too large": {map[string]string{"xclip": offers(`image/png\n`, printPNG+"; head -c "+strconv.Itoa(api.MaxPasteImage)+" /dev/zero")},
			x11, false, false, ErrTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			fakeTools(t, c.scripts)
			ctx, cancel := context.WithTimeout(t.Context(), deadline)
			defer cancel()
			data, err := readLinux(ctx, c.wsl, c.away, environment(c.env))
			if !errors.Is(err, c.want) || c.want == nil && string(data) != somePNG {
				t.Errorf("%.40q, %v", data, err)
			}
		})
	}
}

func TestReadMac(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	last := `for file; do :; done; `
	for script, want := range map[string]error{last + printPNG + ` > "$file"`: nil, last + `: > "$file"; exit 1`: ErrNoImage} {
		dir := fakeTools(t, map[string]string{"osascript": script})
		data, err := readMac(t.Context(), filepath.Join(dir, "osascript"))
		if !errors.Is(err, want) || want == nil && string(data) != somePNG {
			t.Errorf("%q, %v, want %v", data, err, want)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(tmp, "qcrew-*")); len(left) > 0 {
		t.Errorf("left %q", left)
	}
}

// A tool that hangs ends with the time it is given.
func TestToolThatHangs(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pid")
	fakeTools(t, map[string]string{"xclip": "echo $$ > '" + file + "'; exec sleep 600"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		_, err := readLinux(ctx, false, false, environment("DISPLAY=:0"))
		ended <- err
	}()
	var pid int
	testutil.WaitFor(t, deadline, "the tool", func() bool {
		text, _ := os.ReadFile(file)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(text)))
		return pid != 0 && strings.HasSuffix(string(text), "\n")
	})
	cancel()
	select {
	case err := <-ended:
		if !errors.Is(err, ErrNoImage) {
			t.Error(err)
		}
	case <-time.After(deadline):
		t.Fatal("the tool holds up the reader")
	}
	if testutil.Alive(pid) {
		t.Error("the tool still runs")
	}
}
