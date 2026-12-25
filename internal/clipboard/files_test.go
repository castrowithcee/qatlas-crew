package clipboard

import (
	"reflect"
	"runtime"
	"slices"
	"testing"
)

// What terminals type for dropped files, from their source or, for Terminal of macOS, as observed:
//   - Windows Terminal, TermControl.cpp, _DragDropHandler and _translatePathInPlace
//   - kitty, window.py, on_drop and paste_with_actions
//   - Ghostty, NSPasteboard+Extension.swift, Ghostty.Shell.swift and apprt/gtk/class/surface.zig
//   - iTerm2, PTYTextView.m, performDragOperation, and NSStringITerm.m
//   - VTE as in GNOME Terminal, terminal-util.cc
func TestDroppedFiles(t *testing.T) {
	two := []string{"/home/a b.txt", "/home/it's"}
	for name, c := range map[string]struct {
		text string
		wsl  bool
		want []string
	}{
		"Terminal of macOS":              {`/home/a\ b.txt /home/it\'s `, false, two},
		"iTerm2":                         {`/home/a\ b.txt /home/it\'s`, false, two},
		"iTerm2 with quotes":             {`'/home/a b.txt' '/home/it'\''s'`, false, two},
		"Ghostty on macOS":               {`/home/a\ b.txt /home/it\'s`, false, two},
		"Ghostty on Linux":               {"/home/a\\ b.txt\r/home/it\\'s\r", false, two},
		"kitty":                          {"/home/a b.txt\r/home/it's", false, two},
		"kitty at a prompt":              {`'/home/a b.txt' '/home/it'"'"'s'`, false, two},
		"VTE":                            {`'/home/a b.txt' '/home/it'\''s' `, false, two},
		"addresses":                      {"file:///home/a%20b.txt\r\nfile://localhost/home/it's", false, two},
		"one plain path":                 {"/home/a.txt", false, []string{"/home/a.txt"}},
		"a folder":                       {"/home/docs/", false, []string{"/home/docs"}},
		"Windows Terminal and WSL":       {`'/mnt/c/a b.txt' '/mnt/c/it'\''s'`, true, []string{"/mnt/c/a b.txt", "/mnt/c/it's"}},
		"Windows Terminal, untranslated": {`"C:\Users\a b.txt" D:\c.txt`, true, []string{"/mnt/c/Users/a b.txt", "/mnt/d/c.txt"}},
		"WSL from Windows":               {`\\wsl.localhost\Debian\home\a.txt`, true, []string{"/home/a.txt"}},
	} {
		readings, named := droppedFiles(c.text, false, c.wsl)
		if !named || !slices.ContainsFunc(readings, func(r []string) bool { return slices.Equal(r, c.want) }) {
			t.Errorf("%s: %q, %t", name, readings, named)
		}
	}
}

func TestDroppedFilesOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("paths are cleaned as the system does")
	}
	two := []string{`C:\Users\a b.txt`, `D:\it's.txt`}
	for name, text := range map[string]string{
		"Windows Terminal": `"C:\Users\a b.txt" D:\it's.txt`,
		"translated":       `'C:/Users/a b.txt' 'D:/it'\''s.txt'`,
		"addresses":        "file:///C:/Users/a%20b.txt\rfile:///D:/it's.txt",
	} {
		readings, named := droppedFiles(text, true, false)
		if !named || !slices.ContainsFunc(readings, func(r []string) bool { return slices.Equal(r, two) }) {
			t.Errorf("%s: %q, %t", name, readings, named)
		}
	}
}

func TestTextThatNamesNoFiles(t *testing.T) {
	for _, text := range []string{"", " \n", "word", "/", "a/b", "see /etc/hosts", "/etc/hosts and more", "'/etc/hosts", "https://example.com/a"} {
		if readings, _ := droppedFiles(text, false, true); text != "/etc/hosts and more" && text != "'/etc/hosts" && len(readings) > 0 {
			t.Errorf("%q is read as %q", text, readings)
		}
	}
	// A line may be the name of one file, whatever it contains.
	if readings, _ := droppedFiles("/etc/hosts and more", false, false); !reflect.DeepEqual(readings, [][]string{{"/etc/hosts and more"}}) {
		t.Errorf("%q", readings)
	}
	for text, want := range map[string]bool{`C:\Users\a.txt`: true, "/help": false, "/srv/a.txt": true, "some text": false} {
		if readings, named := droppedFiles(text, false, false); named != want || text[0] == 'C' && len(readings) > 0 {
			t.Errorf("%q: %q, %t", text, readings, named)
		}
	}
}
