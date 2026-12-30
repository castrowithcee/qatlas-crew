package files

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// counts imitates the counts of a server. Its fields change only between answers.
type counts struct {
	folders map[string]api.FileUsage // by the path below the root of the list
	started []string                 // the counted folders
	ended   []string
	// going is how many reads still say that the count goes on.
	going int
}

func demoCounts() *counts {
	return &counts{folders: map[string]api.FileUsage{
		"": {Used: 4_200_000, Partly: true, Entries: []api.FileUsageEntry{
			{Name: "docs", Dir: true, Used: 3_000_000}, {Name: "shut", Dir: true, Unreadable: true, Partly: true, Used: 4096},
			{Name: "bad\x1b[2J", Used: 800_000}, {Count: 7, Used: 1024},
		}},
		"docs":      {Used: 3_000_000, Entries: []api.FileUsageEntry{{Name: "old", Dir: true, Used: 3_000_000}}},
		"docs/old":  {Used: 3_000_000, Entries: []api.FileUsageEntry{{Name: "dump.sql", Used: 3_000_000}}},
		"shut":      {Used: 4096, Partly: true},
		"nothing":   {},
		"docs/gone": {Failed: true, Reason: "no such file or folder"},
	}}
}

func (c *counts) serve(s *clienttest.Server) {
	s.Answer(api.MethodFilesUsageStart, func(raw json.RawMessage) (any, string) {
		c.started = append(c.started, decode[api.FilesAt](raw).Path)
		return api.FileUsageStarted{Job: fmt.Sprint(len(c.started))}, ""
	})
	s.Answer(api.MethodFilesUsageRead, func(raw json.RawMessage) (any, string) {
		p := decode[api.FileUsageRead](raw)
		n := 0
		fmt.Sscan(p.Job, &n)
		if n != len(c.started) || slices.Contains(c.ended, p.Job) {
			return nil, api.CodeNotFound
		}
		out := c.folders[strings.Trim(c.started[n-1]+"/"+p.Path, "/")]
		if c.going > 0 {
			c.going--
			out.Counted = 5
		} else {
			out.Done = true
		}
		return out, ""
	})
	s.Answer(api.MethodFilesUsageEnd, func(raw json.RawMessage) (any, string) {
		c.ended = append(c.ended, decode[api.FileUsageRef](raw).Job)
		return struct{}{}, ""
	})
}

func usageOf(t *testing.T, width, height int) (*fixture, *counts) {
	t.Helper()
	f := opened(t, width, height, demo())
	c := demoCounts()
	c.serve(f.server)
	return f, c
}

// tapOn clicks without waiting for the answers.
func (f *fixture) tapOn(label string) {
	f.t.Helper()
	for y, line := range f.screen() {
		if at := strings.Index(line, label); at >= 0 {
			f.tap(utf8.RuneCountInString(line[:at]), y)
			return
		}
	}
	f.t.Fatalf("no %q to click\n%s", label, strings.Join(f.screen(), "\n"))
}

func TestDiskUsageOfAFolderAndBelow(t *testing.T) {
	for _, size := range []struct {
		name          string
		width, height int
	}{{"usage", 100, 24}, {"usage_narrow", 40, 20}} {
		t.Run(size.name, func(t *testing.T) {
			f, c := usageOf(t, size.width, size.height)
			f.rightClick("..")
			f.click("Disk usage")
			f.see("Disk usage", "at least 4.0 MB", "docs", "≥ 4.0 KB", "(not readable)", "7 smaller", "Back", "Refresh")
			f.gone(" Up", "\x1b[2J")
			f.snapshot(size.name)
			f.click("docs")
			f.see("/work/demo/docs", "old", "Up")
			f.click("old")
			f.see("dump.sql")
			f.click("Up")
			f.see("old")
			f.click("Up")
			f.see("7 smaller")
			f.click("shut")
			f.see("This folder cannot be read.")
			f.press(esc)
			f.gone("Disk usage")
			f.see("main.go")
			if !slices.Equal(c.started, []string{""}) || !slices.Equal(c.ended, []string{"1"}) {
				t.Errorf("started %q, ended %q", c.started, c.ended)
			}
		})
	}
}

func TestDiskUsageFromAFolderGoesUpByCountingAgain(t *testing.T) {
	f, c := usageOf(t, 100, 24)
	f.rightClick("docs/")
	f.click("Disk usage")
	f.see("/work/demo/docs", "old")
	f.click("Up")
	f.see("7 smaller")
	f.click("Refresh")
	f.press(enter) // into the largest
	f.see("old")
	if !slices.Equal(c.started, []string{"docs", "", ""}) {
		t.Errorf("started %q", c.started)
	}
}

func TestDiskUsageFromTheActions(t *testing.T) {
	f, c := usageOf(t, 40, 20)
	f.click("Switch")
	f.click("Actions")
	f.type_("disk usage")
	f.press(enter)
	f.see("Disk usage", "Back")
	if len(c.started) != 1 {
		t.Errorf("started %q", c.started)
	}
}

func TestDiskUsageWhileItIsCounted(t *testing.T) {
	f, c := usageOf(t, 100, 24)
	c.going = 3
	f.rightClick("..")
	f.click("Disk usage") // settles only once the count is done
	f.see("at least 4.0 MB")
	f.gone("Counting")
	if c.going != 0 {
		t.Errorf("%d reads left", c.going)
	}
}

func TestLeavingEndsTheCount(t *testing.T) {
	for name, leave := range map[string]func(*fixture){
		"back": func(f *fixture) { f.press(esc) },
		"tab":  func(f *fixture) { f.leave() },
	} {
		t.Run(name, func(t *testing.T) {
			f, c := usageOf(t, 100, 24)
			c.going = 1 << 30
			f.rightClick("..")
			f.tapOn("Disk usage")
			testutil.WaitFor(t, deadline, "a part", func() bool { f.wake(); return f.shows("Counting… 5 entries") })
			leave(f)
			f.settle()
			if !slices.Equal(c.ended, []string{"1"}) {
				t.Errorf("ended %q", c.ended)
			}
		})
	}
}

// The count that starts after the view was left is ended too, and does not come back.
func TestDiskUsageLeftBeforeItStarted(t *testing.T) {
	f, c := usageOf(t, 100, 24)
	f.rightClick("..")
	f.tapOn("Disk usage")
	f.tapOn("Back")
	f.settle()
	f.gone("Disk usage")
	testutil.WaitFor(t, deadline, "the end", func() bool { f.wake(); return len(f.server.Requests()) > 0 || len(c.ended) > 0 })
	f.settle()
	if !slices.Equal(c.ended, []string{"1"}) {
		t.Errorf("ended %q", c.ended)
	}
}

func TestDiskUsageOfAnEmptyFolder(t *testing.T) {
	f, c := usageOf(t, 100, 24)
	c.folders[""] = api.FileUsage{Sizes: true}
	f.rightClick("..")
	f.click("Disk usage")
	f.see("This folder is empty.", "Sizes of files, not the room on disk.")
}

func TestDiskUsageNeedsANewerServer(t *testing.T) {
	f := opened(t, 100, 40, demo(), proto.CapFilesUsage)
	f.rightClick("..")
	f.click("Disk usage")
	f.see("Update needed", "Disk usage needs a newer version of qcrew.")
}
