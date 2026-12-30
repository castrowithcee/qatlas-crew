package files

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// permits is a server that knows owners and permissions. Entries it is not told about are plain files.
type permits struct {
	is      map[string]api.EntryPermissions
	asked   []api.FilesPermissionsSet
	refuse  string        // the code of the next answers, "" for none
	results []api.FileJob // of each reading of a job, the last one again and again
	stopped bool
}

func permitted(f *fixture) *permits {
	p := &permits{is: map[string]api.EntryPermissions{
		"docs":      {Kind: api.FileKindDir, Mode: 0o755 | api.ModeSetgid, Owner: "ada", Group: "team", Own: true},
		"notes.txt": {Kind: api.FileKindFile, Mode: 0o600, Owner: "bob", Group: "team"},
	}, results: []api.FileJob{{Done: true, Files: 1, TotalFiles: 1}}}
	f.server.Answer(api.MethodFilesPermissionsRead, func(raw json.RawMessage) (any, string) {
		out := api.FilesPermissions{Sudo: true}
		for _, path := range decode[api.FilesPermissionsRead](raw).Paths {
			e, ok := p.is[path]
			if !ok {
				e = api.EntryPermissions{Kind: api.FileKindFile, Mode: 0o644, Owner: "ada", Group: "ada", Own: true}
			}
			out.Entries = append(out.Entries, e)
		}
		return out, ""
	})
	f.server.Answer(api.MethodFilesPermissionsAccounts, func(json.RawMessage) (any, string) {
		return api.FilesAccounts{Users: []string{"ada", "bob", "proxy", "root"}, Groups: []string{"ada", "team"}}, ""
	})
	f.server.Answer(api.MethodFilesPermissionsSet, func(raw json.RawMessage) (any, string) {
		p.asked = append(p.asked, decode[api.FilesPermissionsSet](raw))
		return api.FileJobStarted{Job: "1"}, p.refuse
	})
	f.server.Answer(api.MethodFilesJobRead, func(json.RawMessage) (any, string) {
		if p.stopped {
			return api.FileJob{Done: true, Failed: true, Reason: "Cancelled."}, ""
		}
		out := p.results[0]
		if len(p.results) > 1 {
			p.results = p.results[1:]
		}
		return out, ""
	})
	f.server.Answer(api.MethodFilesJobEnd, func(json.RawMessage) (any, string) { p.stopped = true; return nil, "" })
	return p
}

func bits(set, clear uint32) *api.ModeChange { return &api.ModeChange{Set: set, Clear: clear} }

func (p *permits) want(t *testing.T, want ...api.FilesPermissionsSet) {
	t.Helper()
	show := func(all []api.FilesPermissionsSet) string {
		b, _ := json.Marshal(all)
		return string(b)
	}
	if show(p.asked) != show(want) {
		t.Errorf("asked\n%s, want\n%s", show(p.asked), show(want))
	}
}

// permitting opens the window for the entry name through its menu.
func (f *fixture) permitting(name string) {
	f.t.Helper()
	f.rightClick(name)
	f.choose("Permissions")
}

func (f *fixture) space(times int) {
	f.t.Helper()
	for range times {
		f.press(space)
	}
}

var tab = tea.Key{Code: tea.KeyTab}

func TestPermissionsOfAFile(t *testing.T) {
	f := opened(t, 100, 30, demo())
	p := permitted(f)
	f.permitting(mainGo)
	f.see("Permissions main.go", "Owner", "ada", "Others", "Run", "As a number 644")
	f.gone("Also everything inside", "Asks for sudo")
	f.press(down, right) // the right of the group to write
	f.space(1)
	f.see("As a number 664")
	f.press(right)
	f.space(2) // back to what it was
	f.click("Apply")
	f.see("Permissions changed")
	f.gone("Undo", "As a number")
	p.want(t, api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: f.disk.root}, Paths: []string{mainGo}, Folders: bits(0o020, 0), Files: bits(0o020, 0)})
}

func TestPermissionsOfAFolder(t *testing.T) {
	f := opened(t, 100, 30, demo())
	p := permitted(f)
	f.permitting("docs/")
	f.see("Open", "As a number 2755", "Setgid stays as it is.", "Also everything inside")
	f.snapshot("permissions")
	f.click("Also everything inside")
	f.see("▣ stays as it is", "Open is for folders")
	f.gone("As a number")
	f.press(tea.Key{Code: tea.KeyTab, Mod: tea.ModShift}) // the last one, whether others may open it
	f.space(2)
	f.press(tea.Key{Code: tea.KeyLeft}, tea.Key{Code: tea.KeyLeft})
	f.space(3) // on, off and back
	f.press(tea.Key{Code: tea.KeyUp})
	f.space(1)
	f.click("Apply")
	p.want(t, api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: f.disk.root}, Paths: []string{"docs"}, Folders: bits(0o040, 0o001),
		Files: bits(0o040, 0), Inside: true})
}

func TestPermissionsOfSeveral(t *testing.T) {
	f, _ := two(t)
	p := permitted(f)
	f.ctrlClick("current")
	f.ctrlClick("docs/")
	f.press(keyM)
	f.choose("Permissions")
	f.see("3 entries", "different, stays as it is", "▣ stays as it is", "Asks for sudo", "Files keep who may run them")
	f.snapshot("permissions_several")
	f.space(1) // they all have it
	f.press(down)
	f.space(1)
	f.click("Apply")
	f.gone("selected")
	want := api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: f.disk.root}, Paths: []string{"docs", mainGo, "notes.txt"},
		Folders: bits(0o040, 0o400), Files: bits(0o040, 0o400)}
	slices.Sort(p.asked[0].Paths)
	p.want(t, want)
}

func TestPermissionsSuggestNames(t *testing.T) {
	f := opened(t, 100, 30, demo())
	p := permitted(f)
	f.permitting(mainGo)
	f.press(tea.Key{Code: tea.KeyTab, Mod: tea.ModShift}, tea.Key{Code: tea.KeyTab, Mod: tea.ModShift})
	for range len("ada") {
		f.press(tea.Key{Code: tea.KeyBackspace})
	}
	f.see(" stays as it is")
	f.type_("ro")
	f.see(" root ", " proxy ")
	f.press(tab, space)
	f.gone("proxy")
	f.see("Asks for sudo")
	p.refuse = api.CodeInvalid
	f.press(enter)
	f.see("Permissions main.go", "refused.")
	p.refuse = ""
	f.press(enter)
	f.gone("Permissions main.go")
	want := api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: f.disk.root}, Paths: []string{mainGo}, Owner: "root", Folders: bits(0, 0), Files: bits(0, 0)}
	p.want(t, want, want)
}

func TestPermissionsWithoutAChange(t *testing.T) {
	f := opened(t, 100, 30, demo())
	p := permitted(f)
	f.permitting(mainGo)
	f.click("Apply")
	f.permitting(mainGo)
	f.press(esc)
	f.gone("As a number")
	if p.want(t); len(p.asked) != 0 {
		t.Error("something was changed")
	}
	f.rightClick("current")
	f.see("Rename")
	f.gone("Permissions") // a link has none
}

func TestPermissionsShowProgressAndStop(t *testing.T) {
	f := opened(t, 100, 30, demo())
	p := permitted(f)
	p.results = []api.FileJob{{}, {Files: 3, TotalFiles: 9}}
	f.permitting("docs/")
	f.space(1)
	f.click("Apply")
	f.see("Changing permissions", "3 of 9 entries")
	f.snapshot("permissions_working")
	f.click("Stop")
	f.see("Stopped. What was changed before stays so.")
	f.gone("Changing permissions", "Permissions changed")
	if !p.stopped {
		t.Error("the server was not told")
	}
}

func TestPermissionsNameWhatStays(t *testing.T) {
	f := opened(t, 100, 30, demo())
	p := permitted(f)
	p.results = []api.FileJob{{Done: true, LeftCount: 2, Left: []api.FileLeft{{Name: "docs/a", Reason: "no permission"}, {Name: "docs/b", Reason: "no permission"}}}}
	f.permitting("docs/")
	f.space(1)
	f.click("Apply")
	f.see("2 entries not changed", "docs/a: no permission", "docs/b: no permission")
}

func TestPermissionsWithSudo(t *testing.T) {
	f := sudoOpened(t, api.SudoFiveMinutes, false)
	p := permitted(f.fixture)
	p.is["secret.conf"] = api.EntryPermissions{Kind: api.FileKindFile, Mode: 0o600, Owner: "root", Group: "root"}
	lacks := api.FileJob{Done: true, NoRights: true, LeftCount: 1, Left: []api.FileLeft{{Name: "secret.conf", Reason: "no permission"}}}
	done := api.FileJob{Done: true, Files: 1, TotalFiles: 1}

	p.results = []api.FileJob{lacks}
	f.permitting("secret.conf")
	f.see("Asks for sudo")
	f.space(1)
	f.click("Apply")
	f.see("Password for sudo", "File: /work/demo/secret.conf", "Apply")
	f.press(esc)
	f.see("Not changed", "secret.conf: no permission")
	f.press(enter)

	p.results = []api.FileJob{lacks, done}
	f.permitting("secret.conf")
	f.space(1)
	f.click("Apply")
	f.enterSecret(typed)
	f.see("Permissions changed", "End sudo")
	f.send(f.ends...) // of the hint

	p.results = []api.FileJob{lacks, done}
	f.permitting("secret.conf")
	f.see("Uses sudo")
	f.space(1)
	f.click("Apply")
	f.gone("Password for sudo")
	var asked []string
	for _, one := range p.asked {
		asked = append(asked, fmt.Sprint(one.Sudo))
	}
	if got := strings.Join(asked, " "); got != "false false true false true" {
		t.Errorf("sudo: %s", got) // never without being needed
	}
}

func TestPermissionsAskForSudoAgain(t *testing.T) {
	f := sudoOpened(t, api.SudoFiveMinutes, false)
	p := permitted(f.fixture)
	f.open("secret.conf")
	f.enterSecret(typed) // which this server forgets
	f.listed()
	p.results = []api.FileJob{{Done: true, NoRights: true, LeftCount: 1}}
	f.server.Answer(api.MethodFilesPermissionsSet, func(raw json.RawMessage) (any, string) {
		req := decode[api.FilesPermissionsSet](raw)
		p.asked = append(p.asked, req)
		if req.Sudo {
			return nil, api.CodeSudoClosed
		}
		return api.FileJobStarted{Job: "1"}, ""
	})
	f.permitting("hosts")
	f.space(1)
	f.click("Apply")
	f.see("Password for sudo")
	f.enterSecret(typed)
	f.see("Permissions not changed")
	if len(p.asked) != 3 {
		t.Errorf("asked %d times", len(p.asked))
	}
}

func TestPermissionsOnAnOlderServer(t *testing.T) {
	f := opened(t, 100, 30, demo(), proto.CapFilesPermissions)
	f.permitting(mainGo)
	f.see("Update needed")
	f.gone("As a number")
}

func TestPermissionsInTheNarrowView(t *testing.T) {
	f := opened(t, 45, 30, demo())
	p := permitted(f)
	f.permitting("docs/")
	f.see("Permissions", "Also everything inside", "Cancel", "Apply")
	f.snapshot("permissions_narrow")
	f.click("□") // whether the group may write
	f.click("Apply")
	p.want(t, api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: f.disk.root}, Paths: []string{"docs"}, Folders: bits(0o020, 0), Files: bits(0o020, 0)})
	if got := clienttest.Methods(f.server.Requests()); slices.Contains(got, api.MethodFilesUndo) {
		t.Error(got)
	}
}

// The list of actions finds it for the marked entry.
func TestPermissionsAmongTheActions(t *testing.T) {
	f := opened(t, 100, 30, demo())
	permitted(f)
	f.click(mainGo)
	entries := f.area.MenuEntries()
	if !slices.ContainsFunc(entries, func(e ui.MenuEntry) bool { return e.Label == "Permissions" }) {
		t.Errorf("%+v", entries)
	}
}

func TestPermissionsAreNotForWindows(t *testing.T) {
	f := startOn(t, "windows", 100, 30, demo())
	f.listed()
	f.rightClick(mainGo)
	f.see("Rename")
	f.gone("Permissions")
	f.press(esc)
	f.ctrlClick(mainGo)
	f.press(keyM)
	f.see("Rename")
	f.gone("Permissions")
}
