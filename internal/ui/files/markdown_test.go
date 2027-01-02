package files

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

const guide = "# Guide\n\nSee the [code](../main.go), the [site](https://example.org/a), " +
	"the [gone](missing.md) and the [mail](mailto:a@example.org).\n\n- one\n- two\n\n| Name | Value |\n|------|------|\n| a | 1 |\n"

func mdDisk(content string) *disk {
	d := demo()
	d.folders[key(d.root, "")] = append(d.folders[key(d.root, "")], file("README.MD"), file("big.md"))
	d.files[key(d.root, "README.MD")] = text(content)
	d.files[key(d.root, "docs/guide.md")] = text(content)
	d.files[key(d.root, "big.md")] = text("# Big\n\n" + strings.Repeat("x\n", maxFormatted/2+1))
	return d
}

// spy takes the web addresses the area opens, so that no test starts a browser.
type spy struct {
	ui.Host
	opened []string
}

func (s *spy) OpenAddress(url string) { s.opened = append(s.opened, url) }

func TestMarkdownShowsFormattedAndRemembersTheSwitch(t *testing.T) {
	saved := filepath.Join(t.TempDir(), "sidebar.json")
	side, err := ui.LoadSidebar(saved)
	if err != nil {
		t.Fatal(err)
	}
	f := startWith(t, side, "", 100, 24, mdDisk(guide))
	f.listed()
	f.open("README.MD")
	f.see("Source", "Guide", "• one")
	f.gone("# Guide", "|---")
	f.snapshot("markdown")

	f.click("Source")
	f.see("# Guide", "| Name | Value |", "Formatted")
	again, err := ui.LoadSidebar(saved)
	if err != nil || !again.MarkdownSource() {
		t.Errorf("not remembered: %v", err)
	}
	f.listed()
	f.open("docs/")
	f.click("guide.md")
	f.press(enter)
	f.see("# Guide", "Formatted") // the next file takes the choice over
	f.click("Formatted")
	f.see("• one", "Source")
	f.gone("# Guide")
}

func TestOnlyMarkdownOfASensibleSizeHasTheSwitch(t *testing.T) {
	f := opened(t, 100, 24, mdDisk(guide))
	f.open("README.MD")
	f.see("Source")
	f.click("Blame") // which always shows the source
	f.see("# Guide")
	f.gone("Source", "Formatted")
	f.listed()
	f.open("main.go")
	f.gone("Source", "Formatted")
	f.listed()
	f.open("big.md")
	f.see("# Big")
	f.gone("Source", "Formatted")
}

func TestAMarkdownLinkOpensOnCtrlClickAlone(t *testing.T) {
	f := opened(t, 100, 30, mdDisk(guide))
	f.open("docs/")
	f.click("guide.md")
	f.press(enter)
	file := f.file()
	web := &spy{Host: file.host}
	file.host = web

	f.click("site")
	f.see("Ctrl+click a link to open it.")
	if len(web.opened) != 0 || len(f.opened) != 1 {
		t.Fatalf("a plain click opened %v", web.opened)
	}
	f.ctrlClick("site")
	if len(web.opened) != 1 || web.opened[0] != "https://example.org/a" {
		t.Errorf("opened %v", web.opened)
	}
	f.ctrlClick("mail")
	f.see("Only web addresses and paths of files open")
	f.ctrlClick("gone")
	f.see("There is no file docs/missing.md to open.")
	if len(web.opened) != 1 || len(f.opened) != 1 {
		t.Errorf("opened %v and %d files", web.opened, len(f.opened))
	}
	f.ctrlClick("code")
	f.see("package main", "println")
	if got := f.file(); got == nil || got.path != "main.go" || got.root != file.root {
		t.Errorf("opened %+v", got)
	}
}

func TestSelectingInFormattedMarkdownCopies(t *testing.T) {
	f := opened(t, 100, 24, mdDisk(guide))
	f.open("README.MD")
	x, y := f.at("• one")
	f.pull(x, y, x+4, y+1)
	f.copied_("• one\n• two")
}

func TestPathsOfLinksAreThoseOfTheMachine(t *testing.T) {
	f := opened(t, 100, 24, mdDisk(guide))
	f.open("docs/")
	f.click("guide.md")
	f.press(enter)
	file := f.file()
	for dest, want := range map[string][2]string{
		"other.md":         {"/work/demo", "docs/other.md"},
		"./sub/a b.md":     {"/work/demo", "docs/sub/a b.md"},
		"../../outside.md": {"/work", "outside.md"},
		"/etc/hosts":       {"/etc", "hosts"},
	} {
		at, ok := file.linked(dest)
		if !ok || at.Root != want[0] || at.Path != want[1] {
			t.Errorf("%q leads to %q in %q", dest, at.Path, at.Root)
		}
	}
}

func TestAMarkdownFileOpensAtALineAndKeepsItOnReload(t *testing.T) {
	long := "# Top\n\n" + strings.Repeat("filler\n\n", 100) + "## Needle\n\n" + strings.Repeat("after\n\n", 100)
	d := mdDisk(long)
	f := opened(t, 100, 20, d)
	f.area.openFile(d.root, "README.MD", ui.FileSpot{Line: 203, Query: "Needle"})
	f.settle()
	f.see("Needle", "match 1/1")
	f.gone("## Needle", "Top")
	f.press(esc)
	f.onDisk(func(d *disk) { d.files[key(d.root, "README.MD")] = text(long + "\nnew end\n") })
	f.refresh()
	f.see("Needle")
	f.gone("## Needle")
	f.click("Source")
	f.see("## Needle")
	f.click("Formatted")
	f.see("Needle")
	f.gone("## Needle", "Top")
}

func TestMarkdownOfTheMenuAndANarrowScreen(t *testing.T) {
	f := opened(t, 100, 24, mdDisk(guide))
	entries := f.area.markdownChoices(target{place: f.area.at, name: "README.MD", kind: "file"})
	if len(entries) != 1 || entries[0].Label != "Source" {
		t.Errorf("entries %+v", entries)
	}
	n := opened(t, 40, 24, mdDisk(guide))
	n.open("README.MD")
	n.see("Guide")
	n.gone("# Guide")
	n.snapshot("markdown_narrow")
}
