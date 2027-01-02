package files

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

const front = "---\ndescription: >\n  What the guide is for,\n  in two lines.\nedit: shared\ntags:\n  - orders\n---\n\n"

// everyMarkdown has each element that the formatted view draws.
const everyMarkdown = front + "# Guide\n\nPlain **bold**, *slanted* and `code`.\n\n## Lists\n\n- one\n  - inner\n    1. first\n    2. second\n\nTasks:\n\n" +
	"- [ ] open\n- [x] ticked\n\n> A quote\n> goes on.\n\n```go\nfunc main() {}\n```\n\n" +
	"| Name | Value |\n|------|------:|\n| a | 1 |\n\n[code](../main.go) and <b>html</b> in text.\n\n<div>\na block\n</div>\n\n---\n\nend\n"

func TestFrontmatterShowsEachEntryOnItsOwnRow(t *testing.T) {
	f := opened(t, 100, 50, mdDisk(everyMarkdown))
	f.open("README.MD")
	f.see("description  What the guide is for,", "             in two lines.", "edit         shared", "tags         - orders")
	f.gone("description: >", "edit: shared", "---\n")
	f.snapshot("markdown_elements")

	f.click("Source")
	f.see("description: >", "edit: shared")
	f.click("Formatted")
	f.see("edit         shared")
}

func TestFrontmatterIsEditedFormatted(t *testing.T) {
	d := mdDisk(everyMarkdown)
	f := editing(t, 100, 50, d, "README.MD")
	f.see("description: >", "• one") // the cursor starts in the frontmatter
	f.click("in two lines.")
	line, column := f.editor().editor.Position()
	f.click("Source")
	f.see("edit: shared", "# Guide")
	f.click("Formatted")
	if l, c := f.editor().editor.Position(); line != 4 || l != line || c != column {
		t.Errorf("the cursor went from %d, %d to %d, %d", line, column, l, c)
	}
	f.click("Plain")
	f.see("description  What the guide is for,", "             in two lines.", "edit         shared")
	f.snapshot("markdown_editor_elements")

	f.click("shared") // on the drawn value
	if l, _ := f.editor().editor.Position(); l != 5 {
		t.Errorf("a click on the value of line 5 went to %d", l)
	}
	f.press(end)
	f.type_("X")
	f.press(save)
	f.see("Saved.")
	want := strings.Replace(everyMarkdown, "shared", "sharedX", 1)
	if w := d.written; len(w) != 1 || w[0].Text != want {
		t.Errorf("written %+v, want %q", w, want)
	}
}

func TestAFileOpensAtALineOfItsFrontmatter(t *testing.T) {
	long := "---\n" + strings.Repeat("filler: a\n", 60) + "needle: here\n" + strings.Repeat("after: b\n", 60) + "---\n\ntext\n"
	d := mdDisk(long)
	f := opened(t, 100, 20, d)
	f.area.openFile(d.root, "README.MD", ui.FileSpot{Line: 62, Query: "here"})
	f.settle()
	f.see("needle  here", "match 1/1")
	f.press(esc)
	first := f.file().firstLine(f.file().doc)
	f.click("Source")
	f.see("needle: here")
	f.click("Formatted")
	f.see("needle  here")
	if l := f.file().firstLine(f.file().doc); first < 55 || l != first {
		t.Errorf("the first line went from %d to %d", first, l)
	}
}
