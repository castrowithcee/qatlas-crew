package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/news"
)

const testNews = `## v1.3.0
- not there yet

## v1.1.0

### Pictures in the terminal
Programs can show images right in their pane.

### Snippets everywhere
One collection, shared with other tools.

### Fixed
- Empty areas keep the background color of a program.
- Your last tab is back after you connect.

## v1.0.5
- A step that was skipped
`

func newsDialog(f *fixture) *dialog {
	f.t.Helper()
	d, ok := f.model.pop.(*dialog)
	if !ok {
		f.t.Fatal("no window")
	}
	return d
}

func TestUpdateWindowSaysWhatIsNew(t *testing.T) {
	for name, width := range map[string]int{"news_update": wide, "news_update_narrow": 40} {
		var f *fixture
		if width == 40 {
			f = startNarrow(t, width, 30, panes)
		} else {
			f = start(t, width, 24, panes)
		}
		u := updating(f, "v1.1.0")
		var asked string
		u.Notes = func(v string) (string, error) { asked = v; return testNews, nil }
		f.model.do("update")
		f.settle()
		f.asks(updateWindow)
		f.snapshot(name)
		if asked != "v1.1.0" {
			t.Errorf("asked for %q", asked)
		}
	}
}

// Whoever skips versions gets the news of all of them.
func TestUpdateWindowWithSkippedVersions(t *testing.T) {
	f := start(t, wide, 24, panes)
	u := updating(f, "v1.3.0")
	u.Notes = func(string) (string, error) { return testNews, nil }
	f.model.do("update")
	f.settle()
	lines := strings.Join(newsDialog(f).lines, "\n")
	for _, want := range []string{"not there yet", "Pictures in the terminal", "A step that was skipped"} {
		if !strings.Contains(lines, want) {
			t.Errorf("%q is missing in %q", want, lines)
		}
	}
}

func TestUpdateWithoutUsableNews(t *testing.T) {
	for name, notes := range map[string]func(string) (string, error){
		"no network":    func(string) (string, error) { return "", errors.New("offline") },
		"broken":        func(string) (string, error) { return "<html>", nil },
		"other version": func(string) (string, error) { return "## v9.0.0\n- else\n", nil },
	} {
		f := start(t, wide, 20, panes)
		u := updating(f, "v1.1.0")
		u.Notes = notes
		f.model.do("update")
		f.settle()
		if got := newsDialog(f).lines; !slices.Equal(got, []string{"What is new in this version could not be loaded.", "", linkMark + allNews}) {
			t.Errorf("%s: %q", name, got)
		}
		f.press("enter")
		if u.Chosen != "v1.1.0" {
			t.Errorf("%s: the update does not happen", name)
		}
	}
}

func TestForeignNewsAreCleanedAndBounded(t *testing.T) {
	f := start(t, wide, 20, panes)
	u := updating(f, "v1.1.0")
	u.Notes = func(string) (string, error) {
		return "## v1.1.0\n- a\x1b[2J\x0eb\u202e\n" + strings.Repeat("x", 4*newsLineMost) + "\n" +
			strings.Repeat("- y\n", 4*newsMost), nil
	}
	f.model.do("update")
	f.settle()
	got := newsDialog(f).lines
	if got[0] != "· a[2Jb" || len(got[1]) != newsLineMost+3 || len(got) != newsMost+3 {
		t.Errorf("%d lines, %q and %d signs", len(got), got[0], len(got[1]))
	}
}

// started is the screen after a start of v1.1.0, where the user had since before.
func started(t *testing.T, since string, due bool) *fixture {
	t.Helper()
	f := start(t, wide, 24, panes)
	u := newUpdates("")
	u.Running, u.Own = "v1.1.0", testNews
	u.Seen = func() (string, bool) { return since, due }
	f.model.side.Updates = u.Updates
	f.model.resize(wide, 24)
	f.settle()
	return f
}

func TestNewsAfterAnUpdate(t *testing.T) {
	f := started(t, "v1.0.0", true)
	f.asks(whatsNew)
	f.snapshot("news_after_update")
	f.press("enter")
	f.asks("")
	f.model.resize(wide, 20)
	f.settle()
	f.asks("")
	// The menu shows the same again.
	f.model.showOwnNews()
	if lines := strings.Join(newsDialog(f).lines, "\n"); !strings.Contains(lines, "A step that was skipped") {
		t.Errorf("the menu shows %q", lines)
	}
}

func TestNoNewsOfItsOwn(t *testing.T) {
	for name, tt := range map[string]struct {
		since string
		due   bool
	}{
		"another client": {"v1.0.0", false},
		"a step back":    {"v1.2.0", true},
	} {
		if f := started(t, tt.since, tt.due); f.model.pop != nil {
			t.Errorf("%s: a window shows", name)
		}
	}
}

func TestNewsInTheNarrowView(t *testing.T) {
	f := startNarrow(t, 40, 30, panes)
	u := updating(f, "")
	u.Running, u.Own = "v1.1.0", testNews
	f.line("news")
	f.asks(whatsNew)
}

// The notes of the program itself are in the form with a title and a sentence each.
func TestNewsOfThisProgram(t *testing.T) {
	lines := newsLines(news.Between(news.Parse(news.Text), "", "v0.2.0"))
	for i, line := range lines {
		if strings.HasPrefix(line, "· ") {
			t.Errorf("a list is left in %q", line)
		}
		if line == ruleMark && (i+1 >= len(lines) || lines[i+1] == "" || lines[i+1] == ruleMark) {
			t.Errorf("a title without a sentence: %q", lines[i-1])
		}
	}
}

func TestNewsLeadToAllChanges(t *testing.T) {
	f := started(t, "v1.0.0", true)
	var opened []string
	f.model.open = func(url string) error { opened = append(opened, url); return nil }
	f.on(actLink)
	f.asks(whatsNew)
	if !slices.Equal(opened, []string{news.ReleasesURL}) {
		t.Errorf("opened %q", opened)
	}
}
