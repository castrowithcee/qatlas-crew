package files

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/secretfill"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// odd is Markdown nobody would write out again the same way.
const odd = "Title\n=====\n\n*  one\n*  two  \n\n\n+ [ ] open\n\n|a|b|\n|-|:-:|\n|1|2|\n\n__bold__ and\ttab\\\nlast"

func TestMarkdownIsEditedFormatted(t *testing.T) {
	d := mdDisk(guide)
	f := editing(t, 100, 26, d, "README.MD")
	f.see("Source", "Generate", "# Guide", "• one", "Name │ Value")
	f.snapshot("markdown_editor")

	f.type_("My ")
	f.press(down, down)
	f.see("My # Guide", "[code](../main.go)")
	line, column := f.editor().editor.Position()
	f.click("Source")
	f.see("Formatted", "- one", "| Name | Value |")
	if l, c := f.editor().editor.Position(); l != line || c != column {
		t.Errorf("the cursor went from %d, %d to %d, %d", line, column, l, c)
	}
	if !f.editor().dirty() || f.text() != "My "+guide {
		t.Errorf("switching lost the text: %q", f.text())
	}
	f.click("Formatted")
	f.see("• one")
	for range 3 {
		f.press(undo)
	}
	if f.text() != guide || f.editor().dirty() {
		t.Errorf("undo left %q", f.text())
	}
}

func TestSavingFormattedMarkdownKeepsTheRest(t *testing.T) {
	for name, content := range map[string]api.FileContent{
		"lf":   {Status: api.FileText, Text: odd, Encoding: "utf-8", EOL: api.EOLLF},
		"crlf": {Status: api.FileText, Text: strings.ReplaceAll(odd, "\n", "\r\n"), Encoding: "utf-8-bom", EOL: api.EOLCRLF},
	} {
		t.Run(name, func(t *testing.T) {
			d := mdDisk("")
			d.files[key(d.root, "README.MD")] = content
			f := editing(t, 100, 26, d, "README.MD")
			f.see("• two")
			f.click("two")
			f.press(tea.Key{Code: tea.KeyHome})
			f.press(end)
			f.type_("X")
			f.click("Source")
			f.click("Formatted")
			f.press(save)
			f.see("Saved.")
			want := strings.Replace(content.Text, "two  ", "two  X", 1)
			if w := d.written; len(w) != 1 || w[0].Text != want || w[0].EOL != content.EOL || w[0].Encoding != content.Encoding {
				t.Errorf("written %+v, want %q", w, want)
			}
			f.press(esc)
			f.see("Edit", "• one")
		})
	}
}

func TestTheDraftOfMarkdownComesBackFormatted(t *testing.T) {
	d := mdDisk(guide)
	d.drafts = map[string]api.DraftWrite{key(d.root, "README.MD"): {Revision: revisionOf(text(guide)),
		Text: "kept\n\n" + guide, Encoding: "utf-8", EOL: api.EOLLF}}
	f := editing(t, 100, 26, d, "README.MD")
	f.click("Restore")
	f.see("kept", "• one", "Source")
	f.gone("# Guide")
	f.click("Source")
	f.onDisk(func(d *disk) { d.files[key(d.root, "README.MD")] = text("# Other\n") })
	f.refresh()
	f.see("Changed on disk.", "Formatted", "# Guide")
	f.click("Formatted")
	f.see("Changed on disk.", "• one")
	f.click(" Compare ")
	f.see("+ kept")
	f.gone("Source", "Formatted")
}

func TestFormattedMarkdownIsEditedWhereItWasRead(t *testing.T) {
	d := mdDisk(strings.Repeat("filler\n\n", 100) + "## Needle\n\n" + strings.Repeat("after\n\n", 100))
	f := opened(t, 100, 20, d)
	f.area.openFile(d.root, "README.MD", ui.FileSpot{Line: 201})
	f.settle()
	f.see("Needle")
	file := f.file()
	first := file.firstLine(file.doc)
	f.click("Edit")
	if line, _ := f.editor().editor.Position(); first < 190 || line != first {
		t.Errorf("line %d instead of %d", line, first)
	}
	f.press(esc)
	f.click("Blame")
	f.see("## Needle")
}

func TestOnlyMarkdownOfASensibleSizeIsEditedFormatted(t *testing.T) {
	for _, name := range []string{mainGo, "big.md"} {
		f := editing(t, 100, 24, mdDisk(guide), name)
		f.gone("Source", "Formatted")
	}
}

func TestMarkdownOfRootAndInTheWindow(t *testing.T) {
	d := sudoDisk()
	d.folders[key(d.root, "")] = append(d.folders[key(d.root, "")], file("README.md"))
	secret := text(guide + "\n[conf](secret.conf)\n")
	secret.Owner = "root"
	d.files[key(d.root, "README.md")] = secret
	f := sudoOn(t, d, 30, api.SudoFiveMinutes, false)
	f.server.SetDirs(api.Dirs{Path: "/work/demo"})
	f.window()
	f.open("README.md")
	f.see("• one", "Belongs to root.", "Source")
	f.ctrlClick("conf")
	f.see("secret.conf", "Password for sudo")
}

func TestSecretsInFormattedMarkdown(t *testing.T) {
	d := mdDisk("# Setup\n\n```env\nDB_PASSWORD=\n```\n")
	f := editing(t, 100, 26, d, "README.MD")
	f.side.NewSecret = func(secretfill.Options) (string, error) { return strings.Repeat("z", 12), nil }
	f.click("Generate")
	f.press(enter)
	f.is("<v># Setup\n\n```env\nDB_PASSWORD=\n```\n")
	f.see("Source")
	f.press(undo)
	f.is("# Setup\n\n```env\nDB_PASSWORD=\n```\n")
}

func TestTickingAFormattedBoxIsAChange(t *testing.T) {
	d := mdDisk("# List\n\n- [ ] open\n")
	f := editing(t, 100, 26, d, "README.MD")
	x, y := f.at("open")
	box := strings.TrimRight(string([]rune(f.screen()[y])[:x]), " ")
	f.tap(len([]rune(box))-1, y)
	f.settle()
	f.pause()
	want := "# List\n\n- [x] open\n"
	if f.text() != want || d.drafts[key(d.root, "README.MD")].Text != want {
		t.Errorf("the text is %q, the draft %q", f.text(), d.drafts[key(d.root, "README.MD")].Text)
	}
}

func TestLinksOnWindows(t *testing.T) {
	f := startOn(t, "windows", 100, 24, mdDisk(guide))
	file := NewFile(f.client, `C:\work\demo`, "docs/guide.md")
	for dest, want := range map[string][2]string{
		"../main.go":     {`C:\work\demo`, "main.go"},
		`D:\x\y.md`:      {`D:\x`, "y.md"},
		"../../other.md": {`C:\work`, "other.md"},
	} {
		if at, ok := file.linked(dest); !ok || !slices.Equal([]string{at.Root, at.Path}, want[:]) {
			t.Errorf("%q leads to %q in %q", dest, at.Path, at.Root)
		}
	}
	// Reading from a share signs in to a machine the text names.
	for _, dest := range []string{`\\host\share\x`, `\/host/share/x`, "//host/share/x", `\\?\UNC\host\share\x`, `\\.\pipe\x`} {
		if at, ok := file.linked(dest); ok {
			t.Errorf("%q leads to %q in %q", dest, at.Path, at.Root)
		}
	}
	shared := NewFile(f.client, `\\nas\docs\a`, "guide.md")
	if at, ok := shared.linked("../b/x.md"); !ok || at.Root != `\\nas\docs\b` || at.Path != "x.md" {
		t.Errorf("on a share the link leads to %q in %q", at.Path, at.Root)
	}
}

func TestTheFormattedEditorOnANarrowScreen(t *testing.T) {
	f := editing(t, 40, 24, mdDisk(guide), "README.MD")
	f.see("• one")
	f.snapshot("markdown_editor_narrow")
}
