//go:build !windows

package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// shown is the text of the focused pane without its line breaks.
func shown(c *client.Client) string {
	var text strings.Builder
	if screen := c.Screen(c.Focused()); screen != nil {
		for _, cell := range screen.Cells {
			text.WriteString(cell.Text)
		}
	}
	return text.String()
}

// An image goes through ssh into a file there, whose path the program gets.
func TestImageReachesTheMachine(t *testing.T) {
	here, there := otherMachine(t)
	startSession(t, there, "work")
	conn, err := (&far{ssh: sshTo(here, "dev@example.com", ""), session: "work"}).connect(io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	c, err := client.Attach(conn, api.Size{Cols: 200, Rows: 24}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	until := func(what string, done func() bool) {
		t.Helper()
		testutil.WaitFor(t, deadline, what, func() bool {
			if err := c.Sync(); err != nil {
				t.Fatal(err)
			}
			return done()
		})
	}
	c.Act(api.MethodSpaceCreate, api.SpaceCreate{Focus: true, Launch: api.Launch{Command: []string{"cat"}}})
	settled := false
	c.Ordered(func() { settled = true })
	until("the space", func() bool { return settled })
	if !c.TakesImages() {
		t.Fatal("the server there takes no images")
	}

	image := bytes.Repeat([]byte("0123456789"), 100_000)
	copy(image, "\x89PNG\r\n\x1a\n")
	sent := false
	c.PasteImage(c.Focused(), image, func(err error) {
		if sent = true; err != nil {
			t.Error(err)
		}
	})
	until("the image", func() bool { return sent })
	s, err := session.Open(there, "work")
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(s.StateDir(), "pasted", "*.png"))
	if len(files) != 1 {
		t.Fatalf("kept %q", files)
	}
	if got, err := os.ReadFile(files[0]); err != nil || !bytes.Equal(got, image) {
		t.Errorf("the file differs from the image, %v", err)
	}
	until("the path", func() bool { return strings.Contains(shown(c), files[0]) })
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(files[0]); !os.IsNotExist(err) {
		t.Errorf("the image outlives the session: %v", err)
	}
}
