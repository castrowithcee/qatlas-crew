package vt

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const crashChildEnv = "QCREW_VT_CRASH_CHILD"

// A crash in libghostty ends the whole process, so the sequences run in a
// child process and the parent reports a crash as a plain test failure.
func TestLinkSurvivesCursorPageChange(t *testing.T) {
	if os.Getenv(crashChildEnv) == "1" {
		linkPageChangeSequences(t)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestLinkSurvivesCursorPageChange$", "-test.count=1")
	cmd.Env = append(os.Environ(), crashChildEnv+"=1")
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatalf("child process did not exit: %v", err)
	}
	if err != nil {
		t.Fatalf("libghostty crashed when a cursor with a link moved onto a full page: %v\n%s", err, out)
	}
}

// linkPageChangeSequences fills the style table of a page through output,
// moves to the next page, starts a bold link and jumps back. When the table
// is exactly full the jump grows the page while the cursor carries the link.
// The exact fill level depends on library internals, so it tries a range.
func linkPageChangeSequences(t *testing.T) {
	const cols, rows = 215, 10
	for styles := 100; styles <= 300; styles++ {
		var fill strings.Builder
		for i := 1; i <= styles; i++ {
			fmt.Fprintf(&fill, "\x1b[48;2;%d;%d;%dm ", i>>16, i>>8&0xff, i&0xff)
		}
		fill.WriteString("\x1b[0m")
		for lines := 205; lines <= 240; lines++ {
			e, err := New(cols, rows)
			if err != nil {
				t.Fatal(err)
			}
			e.Write([]byte(fill.String()))
			e.Write([]byte(strings.Repeat("\r\n", lines)))
			e.Write([]byte("\x1b[1m\x1b]8;id=keep;https://example.com/a\x1b\\\x1b[1;1Hx\x1b]8;;\x1b\\\x1b[0m"))
			e.Close()
		}
	}
}
