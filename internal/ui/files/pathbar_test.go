package files

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

var (
	altLeft  = tea.Key{Code: tea.KeyLeft, Mod: tea.ModAlt}
	altRight = tea.Key{Code: tea.KeyRight, Mod: tea.ModAlt}
	altUp    = tea.Key{Code: tea.KeyUp, Mod: tea.ModAlt}
	ctrlL    = tea.Key{Code: 'l', Mod: tea.ModCtrl}
	tabKey   = tea.Key{Code: tea.KeyTab}
)

// system is demo with folders from the root of the file system on.
func system() *disk {
	d := demo()
	d.folders[key("/", "")] = []api.FileEntry{dir("etc"), dir("root"), dir("work")}
	d.folders[key("/etc", "")] = []api.FileEntry{dir("nginx"), dir("ssh"), file("hosts")}
	d.folders[key("/etc/nginx", "")] = []api.FileEntry{dir("conf.d"), file("nginx.conf")}
	d.folders[key("/etc/nginx/conf.d", "")] = []api.FileEntry{file("site.conf")}
	d.folders[key("/etc/nginx", "conf.d")] = d.folders[key("/etc/nginx/conf.d", "")]
	d.folders[key("/work/demo/docs", "")] = d.folders[key(d.root, "docs")]
	return d
}

func inPath(t *testing.T) *fixture {
	t.Helper()
	return roaming(t, "", system(), api.Dirs{Path: "/work/demo"})
}

// typePath types a path into the field and presses Enter.
func (f *fixture) typePath(path string) {
	f.t.Helper()
	f.press(ctrlL)
	f.press(tea.Key{Code: 'a', Mod: tea.ModCtrl})
	f.type_(path)
	f.press(enter)
}

func (f *fixture) shownAt(root, path string) {
	f.t.Helper()
	if got := f.area.fullOf(f.area.Folder()); got != f.area.fullOf(api.FilesAt{Root: root, Path: path}) {
		f.t.Errorf("shows %q, not %q %q\n%s", got, root, path, strings.Join(f.screen(), "\n"))
	}
}

func TestHistoryLeadsThroughTheFolders(t *testing.T) {
	f := inPath(t)
	f.typePath("/etc/nginx")
	f.see("nginx.conf", "/etc/nginx")
	f.open("conf.d/")
	f.see("site.conf")
	f.press(altLeft)
	f.shownAt("/etc/nginx", "")
	f.press(altLeft)
	f.shownAt("/work/demo", "")
	f.press(altLeft) // there is nothing before
	f.shownAt("/work/demo", "")
	f.press(altRight, altRight)
	f.shownAt("/etc/nginx/conf.d", "")
	f.press(altUp)
	f.shownAt("/etc/nginx", "")
	f.press(altLeft)
	f.shownAt("/etc/nginx/conf.d", "")
	f.onPath("‹")
	f.shownAt("/etc/nginx", "")
	f.onPath("›")
	f.shownAt("/etc/nginx/conf.d", "")
	f.onPath("↑")
	f.shownAt("/etc/nginx", "")

	f.area.ShowFolder(api.FilesAt{Root: "/etc"}) // a place of the sidebar
	f.settle()
	f.press(altLeft)
	f.shownAt("/etc/nginx", "")
}

func TestAFolderOfTheHistoryThatIsGone(t *testing.T) {
	f := inPath(t)
	f.typePath("/etc/nginx")
	f.typePath("/etc")
	f.disk.set(func() { delete(f.disk.folders, key("/etc/nginx", "")) })
	f.press(altLeft)
	f.see("Could not read this folder.", "/etc/nginx")
	f.press(altRight)
	f.see("hosts")
}

func TestEveryPartOfThePathIsClicked(t *testing.T) {
	for label, want := range map[string]string{"/etc": "/", "etc": "/etc", "nginx": "/etc/nginx", "conf.d": "/etc/nginx/conf.d"} {
		f := inPath(t)
		f.typePath("/etc/nginx/conf.d")
		f.see("/etc/nginx/conf.d")
		row := []rune(f.screen()[f.lineOf("/etc/nginx/conf.d")])
		at := strings.Index(string(row), label)
		f.tap(len([]rune(string(row)[:at])), f.lineOf("/etc/nginx/conf.d"))
		f.settle()
		f.shownAt(want, "")
	}
}

// onPath clicks on a sign of the line with the path, which other places of the screen may have too.
func (f *fixture) onPath(sign string) {
	f.t.Helper()
	y := f.lineOf("‹ › ↑")
	line := f.screen()[y]
	start := strings.Index(line, "‹ › ↑")
	at := start + strings.Index(line[start:], sign)
	f.tap(len([]rune(line[:at])), y)
	f.settle()
}

func (f *fixture) lineOf(text string) int {
	f.t.Helper()
	for y, line := range f.screen() {
		if strings.Contains(line, text) {
			return y
		}
	}
	f.t.Fatalf("no %q\n%s", text, strings.Join(f.screen(), "\n"))
	return 0
}

func TestSuggestionsAndCompletion(t *testing.T) {
	f := inPath(t)
	f.click("✐")
	f.see("/work/demo/")
	f.press(tea.Key{Code: 'a', Mod: tea.ModCtrl})
	f.type_("/e")
	f.see("etc/", "Tab completes, Enter goes there, Esc cancels.")
	f.snapshot("window_path")
	f.press(tabKey)
	f.see("/etc/", "nginx/", "hosts")
	f.type_("ng")
	f.press(tabKey)
	f.see("/etc/nginx/")
	f.click("conf.d/")
	f.see("/etc/nginx/conf.d/", "site.conf")
	f.press(enter)
	f.shownAt("/etc/nginx/conf.d", "")

	f.press(ctrlL)
	f.type_("x")
	f.press(esc)
	f.gone("Tab completes")
	f.shownAt("/etc/nginx/conf.d", "")
}

func TestTheHomeFolderInAPath(t *testing.T) {
	f := inPath(t)
	f.typePath("/etc")
	f.typePath("~/docs")
	f.shownAt("/work/demo/docs", "")
	f.typePath("relative")
	f.see("Type an absolute path")
}

func TestAPathToAFileMarksIt(t *testing.T) {
	f := inPath(t)
	f.typePath("/etc/nginx/nginx.conf")
	f.shownAt("/etc/nginx", "")
	if got := f.area.at.markedPath(); got != "nginx.conf" {
		t.Errorf("marked %q\n%s", got, strings.Join(f.screen(), "\n"))
	}

	d := f.disk
	d.set(func() {
		d.folders[key("/etc", "")] = append(d.folders[key("/etc", "")], api.FileEntry{Name: ".secret", Kind: api.FileKindFile, Hidden: true})
	})
	f.typePath("/etc/.secret")
	f.see(".secret")
	if got := f.area.at.markedPath(); got != ".secret" {
		t.Errorf("marked %q", got)
	}
}

func TestAPathThatIsNotThere(t *testing.T) {
	f := inPath(t)
	f.typePath("/etc/none/deeper")
	f.see("There is no /etc/none")
	f.gone("/etc/none/deeper is")
	f.shownAt("/work/demo", "")
	f.press(tea.Key{Code: tea.KeyBackspace})
	f.gone("There is no")
	f.typePath("/etc/hosts/x")
	f.see("/etc/hosts is a file, not a folder")
}

func TestAPathWithoutRights(t *testing.T) {
	f := inPath(t)
	list := f.disk.list
	f.server.Answer(api.MethodFilesList, func(raw json.RawMessage) (any, string) {
		if decode[api.FilesList](raw).Root == "/root" {
			return nil, api.CodeNoRights
		}
		return list(raw)
	})
	f.typePath("/root")
	f.see("Use sudo")
	f.gone("There is no", "Tab completes")
	f.shownAt("/root", "")
}

// A late answer for a field that was closed, or whose text changed, moves nothing.
func TestALateAnswerToAPathIsDropped(t *testing.T) {
	f := inPath(t)
	f.press(ctrlL)
	f.press(tea.Key{Code: 'a', Mod: tea.ModCtrl})
	f.type_("/etc")
	f.send(tea.KeyPressMsg(enter), tea.KeyPressMsg(esc))
	f.settle()
	f.shownAt("/work/demo", "")
}

func TestDrivesInAPath(t *testing.T) {
	d := demo()
	d.root = `C:\Users`
	d.folders[key(d.root, "")] = []api.FileEntry{dir("me")}
	d.folders[key(`C:\`, "")] = []api.FileEntry{dir("Users")}
	d.folders[key(`D:\`, "")] = []api.FileEntry{dir("data")}
	d.folders[key(`D:\data`, "")] = []api.FileEntry{file("a.csv")}
	f := roaming(t, "windows", d, api.Dirs{Path: d.root})
	f.see(`C:\Users`)
	f.server.SetDirs(api.Dirs{Path: api.DirDrives, Dirs: []api.Dir{{Name: `C:\`, Path: `C:\`}, {Name: `D:\`, Path: `D:\`}}})
	f.press(ctrlL)
	f.press(tea.Key{Code: 'a', Mod: tea.ModCtrl})
	f.type_("d")
	f.see(`D:\`)
	f.press(tabKey)
	f.see("data")
	f.press(tabKey, enter)
	f.see("a.csv", `D:\data`)
	f.typePath(`c:/Users`)
	f.see(`C:\Users`, "me/")
	f.press(altLeft)
	f.see("a.csv")
}

func TestAVeryLongPathKeepsItsEnd(t *testing.T) {
	long := "/srv/" + strings.Repeat("averylongfoldername/", 8) + "the-last-one"
	d := system()
	d.folders[key(long, "")] = []api.FileEntry{file("x")}
	f := roaming(t, "", d, api.Dirs{Path: long})
	f.see("…/", "the-last-one")
	f.gone("/srv/averylongfoldername")
	f.press(ctrlL)
	f.see("the-last-one/")
}

func TestNoFieldAndNoSudoKeyInTheViewOfASpace(t *testing.T) {
	f := opened(t, 100, 24, demo())
	f.press(ctrlL, altLeft)
	f.gone("Tab completes")
}

// The window shows the machine one while the machine two is chosen.
func TestSuggestionsComeFromTheMachineOfTheTab(t *testing.T) {
	f := windowAbroad(t)
	f.disk.set(func() { f.disk.folders[key("/work/demo/docs", "")] = f.disk.folders[key(f.disk.root, "docs")] })
	f.press(ctrlL)
	f.type_("d")
	f.onlyOne(api.MethodDirList, api.MethodFilesList)
	f.see("docs/", "Tab completes")
	f.press(tabKey, enter)
	f.onlyOne(api.MethodFilesList)
	f.see("guide.md")
}
