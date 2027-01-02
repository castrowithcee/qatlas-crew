package files

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/highlight"
	"github.com/castrowithcee/qatlas-kit/highlight/code"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

const htmlEnd = `<div class="last">END</div>`

// html is an invented page of at least size bytes with styles and a script.
func html(size int) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<style>\n.card { color: #336699; margin: 4px; }\n</style>\n")
	b.WriteString("<script>\nconst total = 42; // invented\n</script>\n")
	for i := 0; b.Len() < size; i++ {
		fmt.Fprintf(&b, `<div class="card" data-id="%d">An invented item of a made up shop</div>`+"\n", i)
	}
	return b.String() + htmlEnd + "\n"
}

// wantColored checks that the row of the screen with text has colors within it.
func wantColored(t *testing.T, f *fixture, text string) {
	t.Helper()
	for _, row := range strings.Split(f.model.View().Content, "\n") {
		if strings.Contains(ansi.Strip(row), text) {
			if strings.Contains(row, text) {
				t.Errorf("%q has no colors: %q", text, row)
			}
			return
		}
	}
	t.Errorf("no %q on the screen\n%s", text, strings.Join(f.screen(), "\n"))
}

func pageDisk(size int) *disk {
	d := demo()
	d.folders[key(d.root, "")] = append(d.folders[key(d.root, "")], file("page.html"))
	d.files[key(d.root, "page.html")] = text(html(size))
	return d
}

// checkColors opens page.html and looks at its start and end, read and in the editor.
func checkColors(t *testing.T, f *fixture) {
	t.Helper()
	f.open("▯ page.html")
	file := f.file()
	wantColored(t, f, `<html lang="en">`)
	f.press(tea.Key{Code: tea.KeyEnd})
	wantColored(t, f, htmlEnd)
	f.press(tea.Key{Code: tea.KeyHome})
	f.click("Edit")
	if f.editor() == nil {
		t.Fatalf("no editor\n%s", strings.Join(f.screen(), "\n"))
	}
	wantColored(t, f, `<html lang="en">`)
	f.press(tea.Key{Code: tea.KeyEnd, Mod: tea.ModCtrl})
	wantColored(t, f, htmlEnd)
	for _, err := range []error{file.doc.view.HighlightError(), f.editor().editor.HighlightError()} {
		if err != nil {
			t.Error(err)
		}
	}
	f.gone("Colors are missing")
}

func TestHTMLHasColors(t *testing.T) {
	for name, size := range map[string]int{"small": 1 << 10, "300 KB": 300 << 10, "almost 1 MiB": 1<<20 - 1<<10} {
		t.Run(name+" in the files of a space", func(t *testing.T) {
			checkColors(t, opened(t, 100, 24, pageDisk(size)))
		})
		t.Run(name+" in the Files window", func(t *testing.T) {
			checkColors(t, roaming(t, "", pageDisk(size), api.Dirs{Path: "/work/demo"}))
		})
		t.Run(name+" on another machine", func(t *testing.T) {
			f := amongMachines(t, "one")
			d := pageDisk(size)
			d.root = "/srv"
			d.folders = map[string][]api.FileEntry{key("/srv", ""): {file("page.html")}}
			d.files = map[string]api.FileContent{key("/srv", "page.html"): text(html(size))}
			f.goTo("one")
			f.servers["one"].Answer(api.MethodFilesList, d.list)
			f.servers["one"].Answer(api.MethodFilesRead, d.read)
			f.servers["one"].Answer(api.MethodDraftRead, func(json.RawMessage) (any, string) {
				return api.Draft{Available: true}, ""
			})
			f.refresh()
			checkColors(t, f.fixture)
		})
	}
}

func TestTheTextShowsBeforeItsColors(t *testing.T) {
	f := NewFile(nil, "/r", "a.html")
	f.took(f.doc, api.FileContent{Revision: "1", Status: api.FileText, Text: html(300 << 10)}, nil)
	if f.doc.view == nil || f.doc.view.Len() < 1000 {
		t.Fatal("no text")
	}
	if f.recolor(); len(f.cmds) != 1 {
		t.Errorf("%d commands find the colors", len(f.cmds))
	}
}

// failing stands in for the highlighter: it ends at once with err, as one with a lower limit would.
func failing(err error) colorParts {
	return func(context.Context, string, string, func([][]tui.TextSpan)) error { return err }
}

func TestANoteSaysWhyColorsAreMissing(t *testing.T) {
	for name, tt := range map[string]struct {
		file, text, note string
		parts            colorParts
	}{
		"long line": {"page.html", "<p>" + strings.Repeat("x", 20_000) + "</p>\n",
			"Colors are missing on lines longer than 16 KiB.", nil},
		"over the limit":   {"page.html", "<p>", "Colors are missing: the text is too large.", failing(highlight.ErrTooLarge)},
		"stalled":          {"page.html", "<p>", "Colors are missing: coloring took too long.", failing(code.ErrStalled)},
		"busy":             {"page.html", "<p>", "Colors are missing: an earlier coloring is still running.", failing(code.ErrBusy)},
		"failed":           {"page.html", "<p>", "Colors are missing: coloring failed.", failing(errors.New("broken"))},
		"unknown language": {"page.unknown", strings.Repeat("x", 20_000), "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			d := demo()
			d.folders[key(d.root, "")] = []api.FileEntry{file(tt.file)}
			d.files[key(d.root, tt.file)] = text(tt.text)
			f := opened(t, 100, 24, d)
			f.parts = tt.parts
			f.open("▯ " + tt.file)
			for _, state := range []string{"read", "edited"} {
				if state == "edited" {
					f.click("Edit")
					if f.editor() == nil {
						t.Fatalf("no editor\n%s", strings.Join(f.screen(), "\n"))
					}
				}
				if tt.note == "" {
					f.gone("Colors are missing")
				} else {
					f.see(tt.note)
				}
			}
		})
	}
}

func TestColoringEnds(t *testing.T) {
	content := api.FileContent{Revision: "1", Status: api.FileText, Text: "<p>\n"}
	for name, tt := range map[string]struct {
		edit bool
		end  func(f *File)
	}{
		"area closed":      {false, func(f *File) { f.Close() }},
		"other document":   {false, func(f *File) { f.wanted = &ui.FileSpot{Line: 1}; f.take() }},
		"text read anew":   {false, func(f *File) { f.setText(f.doc, "<b>\n") }},
		"editor closed":    {true, func(f *File) { b := f.buf; f.buf = nil; f.discard(b) }},
		"text edited":      {true, func(f *File) { f.buf.editor.Paste("y") }},
		"area with editor": {true, func(f *File) { f.Close() }},
	} {
		t.Run(name, func(t *testing.T) {
			f := NewFile(nil, "/r", "a.html")
			started, ended := make(chan struct{}, 2), make(chan struct{}, 2)
			f.parts = func(ctx context.Context, _, _ string, _ func([][]tui.TextSpan)) error {
				started <- struct{}{}
				<-ctx.Done()
				ended <- struct{}{}
				return ctx.Err()
			}
			f.took(f.doc, content, nil)
			if tt.edit && f.openBuffer(f.doc, content.Text) == nil {
				t.Fatal("no editor")
			}
			f.recolor()
			cmd := f.cmds[0]
			answer := make(chan tea.Msg, 1)
			go func() { answer <- cmd() }()
			testutil.WaitFor(t, deadline, "the coloring", func() bool { return len(started) == 1 })
			tt.end(f)
			testutil.WaitFor(t, deadline, "its end", func() bool { return len(ended) == 1 && len(answer) == 1 })
			f.answered(<-answer) // an outdated answer does no harm
		})
	}
}
