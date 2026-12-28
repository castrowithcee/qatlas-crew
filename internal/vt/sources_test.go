package vt

import (
	"bytes"
	"compress/zlib"
	"errors"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// temporary makes dir the only temporary folder for this test, so that a file
// outside of it is as safe as any file of a test, should the check fail.
func temporary(t testing.TB, dir string) {
	t.Helper()
	old := temporaryDirs
	temporaryDirs = func() []string { return []string{dir} }
	t.Cleanup(func() { temporaryDirs = old })
}

func putFile(t testing.TB, path string, content []byte) string {
	t.Helper()
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func there(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// refused expects an error answer and no image.
func refused(t testing.TB, e *Emulator, control, name string) {
	t.Helper()
	got := string(e.Write([]byte(kitty(control, []byte(name)))).Replies)
	if !strings.HasPrefix(got, "\x1b_Gi=1;E") || strings.Count(got, "\x1b_G") != 1 {
		t.Errorf("%s %q: reply %q", control, name, got)
	}
	if n := len(images(t, e).Images); n != 0 {
		t.Errorf("%s %q: %d images", control, name, n)
	}
}

// shown expects the OK answer and one image with these pixels, then removes it.
func shown(t testing.TB, e *Emulator, control, name string, pixels []byte) {
	t.Helper()
	wantReplies(t, e, kitty(control, []byte(name)), "\x1b_Gi=1;OK\x1b\\")
	if img, _ := one(t, e); !bytes.Equal(img.Pixels, pixels) {
		t.Errorf("%s: %d bytes of pixels, want %d", control, len(img.Pixels), len(pixels))
	}
	e.Write([]byte("\x1b_Ga=d,d=A,q=2\x1b\\"))
}

const rgb = "a=T,i=1,f=24,s=2,v=1"

var six = []byte{1, 2, 3, 4, 5, 6}

func TestSourcesFileAndTemporary(t *testing.T) {
	dir := t.TempDir()
	temporary(t, dir)
	e := imageEmulator(t)
	file := putFile(t, filepath.Join(dir, "plain"), six)
	shown(t, e, rgb+",t=f", file, six)
	shown(t, e, rgb+",t=f", file, six)
	part := putFile(t, filepath.Join(dir, "part"), append([]byte{9, 9}, append(six, 9)...))
	shown(t, e, rgb+",t=f,O=2,S=6", part, six)

	png := pngOf(t, image.NewNRGBA(image.Rect(0, 0, 3, 2)))
	shown(t, e, "a=T,i=1,f=100,t=f", putFile(t, filepath.Join(dir, "png"), png), make([]byte, 24))
	var packed bytes.Buffer
	w := zlib.NewWriter(&packed)
	_, _ = w.Write(six)
	_ = w.Close()
	shown(t, e, rgb+",o=z,t=f", putFile(t, filepath.Join(dir, "z"), packed.Bytes()), six)
	// More than one command of the rewritten transmission.
	large := bytes.Repeat([]byte{7}, 1000*600*3)
	shown(t, e, "a=T,i=1,f=24,s=1000,v=600,c=2,r=2,t=f", putFile(t, filepath.Join(dir, "large"), large), large)

	temp := putFile(t, filepath.Join(dir, "x-"+tempMarker), six)
	shown(t, e, rgb+",t=t", temp, six)
	if there(temp) {
		t.Error("the temporary file stayed")
	}
	// A query reads and removes it too.
	putFile(t, temp, six)
	wantReplies(t, e, kitty("a=q,i=1,f=24,s=2,v=1,t=t", []byte(temp)), "\x1b_Gi=1;OK\x1b\\")
	if there(temp) || len(images(t, e).Images) != 0 {
		t.Error("the query left the file or an image")
	}
}

// A command may come in any pieces.
func TestSourcesInPieces(t *testing.T) {
	dir := t.TempDir()
	e := imageEmulator(t)
	command := "a" + kitty(rgb+",t=f,q=1", []byte(putFile(t, filepath.Join(dir, "f"), six))) + "b"
	var replies []byte
	for i := range len(command) {
		replies = append(replies, e.Write([]byte{command[i]}).Replies...)
		if command[i] == 0x1b && command[i+1] == '\\' {
			if _, err := e.Save(); !errors.Is(err, ErrUnfinished) {
				t.Errorf("saved within a command: %v", err)
			}
		}
	}
	one(t, e)
	if text := visibleText(t, e); len(replies) != 0 || !strings.Contains(text, "a") || !strings.Contains(text, "b") {
		t.Errorf("replies %q, screen %q", replies, text)
	}
}

// A source abandons a transmission the program left open, as in libghostty.
func TestSourcesAfterOpenChunks(t *testing.T) {
	e := imageEmulator(t)
	e.Write([]byte("\x1b_Ga=T,i=1,f=24,s=2,v=1,m=1;AAAA\x1b\\"))
	shown(t, e, rgb+",t=f", putFile(t, filepath.Join(t.TempDir(), "f"), six), six)
}

func TestSourcesRefused(t *testing.T) {
	dir := t.TempDir()
	e := imageEmulator(t)
	file := putFile(t, filepath.Join(dir, "f"), six)
	big := putFile(t, filepath.Join(dir, "big"), nil)
	if err := os.Truncate(big, MaxImageBytes+1); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{
		{"t=f", filepath.Join(dir, "missing")},
		{"t=f", big},
		{"t=f", dir},
		{"t=f", os.DevNull},
		{"t=f", "relative"},
		{"t=f", file + "\x00"},
		{"t=f,O=7", file},
		{"t=f,S=7", file},
		{"t=f,S=x", file},
		{"t=s", "crew-test-is-not-there"},
	} {
		refused(t, e, rgb+","+c[0], c[1])
	}
}

func TestSourcesRemoveOnlyTemporaryFiles(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	temporary(t, dir)
	e := imageEmulator(t)
	unnamed := putFile(t, filepath.Join(dir, "unnamed"), six)
	outside := putFile(t, filepath.Join(elsewhere, "x-"+tempMarker), six)
	for _, path := range []string{unnamed, outside} {
		refused(t, e, rgb+",t=t", path)
		if !there(path) {
			t.Errorf("%s is gone", path)
		}
	}
	if runtime.GOOS == "windows" {
		return // links need a privilege there
	}
	link := func(to, name string) string {
		path := filepath.Join(dir, name)
		if err := os.Symlink(to, path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, target := range []string{outside, unnamed} {
		path := link(target, filepath.Base(target)+"-link-"+tempMarker)
		refused(t, e, rgb+",t=t", path)
		if !there(target) || !there(path) {
			t.Errorf("%s or its link is gone", target)
		}
	}
	// A link to a temporary file removes that file, not the link.
	target := putFile(t, filepath.Join(dir, "y-"+tempMarker), six)
	path := link(target, "link")
	shown(t, e, rgb+",t=t", path, six)
	if there(target) || !there(path) {
		t.Errorf("target there %t, link there %t", there(target), there(path))
	}
	// The temporary folder itself may be behind a link, as on macOS.
	temporary(t, link(t.TempDir(), "folder"))
	behind := putFile(t, filepath.Join(temporaryDirs()[0], "z-"+tempMarker), six)
	shown(t, e, rgb+",t=t", behind, six)
	if there(behind) {
		t.Error("the file behind a link stayed")
	}
}

func TestSourcesHeld(t *testing.T) {
	dir := t.TempDir()
	temporary(t, dir)
	e := imageEmulator(t)
	temp := putFile(t, filepath.Join(dir, "x-"+tempMarker), six)
	e.HoldSources(true)
	refused(t, e, rgb+",t=t", temp)
	if !there(temp) {
		t.Fatal("the file is gone")
	}
	e.HoldSources(false)
	shown(t, e, rgb+",t=t", temp, six)
}

func TestSourcesOffWithoutImages(t *testing.T) {
	dir := t.TempDir()
	temporary(t, dir)
	e := newEmulator(t, 20, 6)
	temp := putFile(t, filepath.Join(dir, "x-"+tempMarker), six)
	wantReplies(t, e, kitty(rgb+",t=t", []byte(temp)), "")
	if !there(temp) {
		t.Error("the file is gone")
	}
}

func TestLocalWindowsPath(t *testing.T) {
	for path, want := range map[string]bool{
		`C:\Users\a\image.png`: true, `d:/tmp/com10.png`: true, `C:\console`: true,
		`\\server\share\x`: false, `//server/share/x`: false, `\\.\pipe\x`: false, `\\?\C:\x`: false,
		`\??\C:\x`: false, `C:x`: false, `\x`: false, `x`: false,
		`C:\a\NUL`: false, `C:\con.png`: false, `C:\a\com1 .txt`: false, `C:\LPT¹`: false, `C:\conin$\x`: false,
	} {
		if got := localWindowsPath(path); got != want {
			t.Errorf("%s: %t", path, got)
		}
	}
}

func TestSourcesTemporaryOfOneTerminal(t *testing.T) {
	temporary(t, t.TempDir())
	dir, other := t.TempDir(), t.TempDir()
	e := imageEmulator(t)
	file := putFile(t, filepath.Join(dir, "a-"+tempMarker), six)
	refused(t, e, rgb+",t=t", file)
	allowed := ""
	e.AllowTemporary(func() string { return allowed })
	refused(t, e, rgb+",t=t", file)
	allowed = dir
	shown(t, e, rgb+",t=t", file, six)
	beside := putFile(t, filepath.Join(other, "b-"+tempMarker), six)
	refused(t, e, rgb+",t=t", beside)
	if there(file) || !there(beside) {
		t.Errorf("left: %v, beside: %v", there(file), there(beside))
	}
}
