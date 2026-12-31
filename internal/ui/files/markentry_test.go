package files

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

var _ ui.EntryMarker = (*Area)(nil)

func TestMarkEntryInTheFilesOfASpace(t *testing.T) {
	d := demo()
	d.folders[key(d.root, "docs")] = append(d.folders[key(d.root, "docs")], api.FileEntry{Name: ".env", Kind: api.FileKindFile, Hidden: true})
	for _, name := range []string{"guide.md", ".env"} {
		f := opened(t, 90, 20, d)
		f.press(esc)
		f.area.ShowDir([]string{"docs"})
		f.area.MarkEntry("docs/" + name)
		f.listed()
		f.marked(name)
	}
}

func TestMarkEntryInTheWindow(t *testing.T) {
	f := inPath(t)
	f.area.ShowFolder(api.FilesAt{Root: "/etc/nginx"})
	f.area.MarkEntry("nginx.conf")
	f.settle()
	f.marked("nginx.conf")
}

// A path in a terminal may have been deleted since it was found.
func TestAFileThatIsGoneWhenItOpens(t *testing.T) {
	d := demo()
	f := opened(t, 90, 20, d)
	d.set(func() { delete(d.files, key(d.root, "main.go")) })
	f.area.openFile(d.root, "main.go", ui.FileSpot{Line: 3})
	f.settle()
	f.see("This file is gone.")
}
