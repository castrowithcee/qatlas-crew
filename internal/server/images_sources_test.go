package server

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// The next server repeats what the program has printed, and reads no file of it
// a second time.
func TestNextServerReadsNoImageSourceAgain(t *testing.T) {
	fake := newFake()
	h := startHolder(t, fake, 0)
	settings := imageSettings(t)
	s := h.imageServer(settings)
	c := s.attachImages()
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.waitCell(t, 10, 20)

	dir := t.TempDir()
	file := filepath.Join(dir, "image")
	temp := filepath.Join(dir, "tty-graphics-protocol-image")
	write := func(content string) {
		t.Helper()
		for _, path := range []string{file, temp} {
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	write(red)
	term.print(t, kitty("a=T,f=32,i=1,p=1,s=1,v=1,c=1,r=1,C=1,t=f", file))
	term.print(t, kitty("a=T,f=32,i=2,p=2,s=1,v=1,c=1,r=1,C=1,t=t", temp))
	term.print(t, "\x1b[3;1Hread")
	c.waitScreen(made.Pane, "read")
	testutil.WaitFor(t, deadline, "two images", func() bool { list, _ := c.placed(made.Pane); return len(list) == 2 })
	if _, err := os.Stat(temp); !os.IsNotExist(err) {
		t.Fatalf("the temporary file stayed: %v", err)
	}
	write("GGGG")
	s.leave()

	s = h.imageServer(settings)
	c = s.attachImages()
	c.waitScreen(made.Pane, "read")
	// Images come after the text. With this one, those read again would come too.
	term.print(t, "\x1b[4;1H"+pixel(3, green))
	testutil.WaitFor(t, deadline, "the new image", func() bool {
		list, _ := c.placed(made.Pane)
		return slices.ContainsFunc(list, func(p proto.ImagePlacement) bool { return p.Row == 3 })
	})
	if list, _ := c.placed(made.Pane); len(list) != 1 {
		t.Errorf("%d images were read again", len(list)-1)
	}
	if _, err := os.Stat(temp); err != nil {
		t.Errorf("the new file was removed: %v", err)
	}
	if !strings.Contains(s.log.String(), "program continued") {
		t.Errorf("log:\n%s", s.log)
	}
}
