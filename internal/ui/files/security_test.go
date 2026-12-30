package files

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// secures is a server on Windows that knows owners and access lists. Entries it is not told about are plain files with
// the list 1.
type secures struct {
	*permits
	is    map[string]api.EntrySecurity
	lists [][]api.AccessEntry
	asked []api.FilesSecuritySet
}

func access(account, level string, scope uint32, raw string) api.AccessEntry {
	rights := map[string]uint32{api.AccessRead: 0x1200a9, api.AccessModify: 0x1301bf, api.AccessFull: 0x1f01ff, api.AccessSpecial: 0x100081}
	return api.AccessEntry{SID: "sid of " + account, Account: account, Level: level, Rights: rights[level], Scope: scope,
		Raw: []byte(raw), Inherited: raw == ""}
}

func denied(e api.AccessEntry) api.AccessEntry { e.Deny = true; return e }

func secured(f *fixture) *secures {
	s := &secures{permits: permitted(f), is: map[string]api.EntrySecurity{
		"docs":      {Kind: api.FileKindDir, Revision: "r1", Owner: `OFFICE-PC\dev`, Inherits: true},
		"notes.txt": {Kind: api.FileKindFile, Revision: "r2", Owner: `OFFICE-PC\other`, Attributes: []string{api.AttributeHidden}, Inherits: true, List: 1},
		"open.txt":  {Kind: api.FileKindFile, Revision: "r3", Owner: `OFFICE-PC\dev`, Open: true, List: 2},
		"empty.txt": {Kind: api.FileKindFile, Revision: "r4", Owner: `OFFICE-PC\dev`, List: 2},
	}, lists: [][]api.AccessEntry{{
		access(`OFFICE-PC\dev`, api.AccessFull, api.ScopeEverything, "own"),
		denied(access(`OFFICE-PC\guest`, api.AccessModify, api.ScopeFiles|api.ScopeNotHere, "guest")),
		access(`BUILTIN\Users`, api.AccessSpecial, api.ScopeEverything, "special"),
		access(`BUILTIN\Administrators`, api.AccessFull, api.ScopeEverything, ""),
		access("CREATOR OWNER", api.AccessFull, api.ScopeEverything|api.ScopeNotHere, ""),
	}, {
		access(`OFFICE-PC\dev`, api.AccessFull, 0, "own of a file"),
		access(`BUILTIN\Administrators`, api.AccessFull, 0, ""),
	}, {}}}
	f.server.Answer(api.MethodFilesSecurityRead, func(raw json.RawMessage) (any, string) {
		out := api.FilesSecurity{Lists: s.lists}
		for _, path := range decode[api.FilesPermissionsRead](raw).Paths {
			e, ok := s.is[path]
			if !ok {
				e = api.EntrySecurity{Kind: api.FileKindFile, Revision: "plain", Owner: `OFFICE-PC\dev`, Inherits: true, List: 1}
			}
			out.Entries = append(out.Entries, e)
		}
		return out, ""
	})
	f.server.Answer(api.MethodFilesSecuritySet, func(raw json.RawMessage) (any, string) {
		s.asked = append(s.asked, decode[api.FilesSecuritySet](raw))
		return api.FileJobStarted{Job: "1"}, s.refuse
	})
	return s
}

func (s *secures) want(t *testing.T, want ...api.FilesSecuritySet) {
	t.Helper()
	got, _ := json.Marshal(s.asked)
	b, _ := json.Marshal(want)
	if string(got) != string(b) {
		t.Errorf("asked\n%s, want\n%s", got, b)
	}
}

// windowsOpened is opened for a server on Windows, with names that the demo lacks.
func windowsOpened(t *testing.T, width int, lacks ...string) *fixture {
	t.Helper()
	d := demo()
	d.folders[key(d.root, "")] = append(d.folders[key(d.root, "")], file("open.txt"), file("empty.txt"))
	f := startOn(t, "windows", width, 36, d, lacks...)
	f.listed()
	return f
}

// removeEntry clicks on the mark behind the last entry of the access list for account.
func (f *fixture) removeEntry(account string) {
	f.t.Helper()
	lines := f.screen()
	for y := len(lines) - 1; y >= 0; y-- {
		if at := strings.LastIndex(lines[y], "×"); at >= 0 && strings.Contains(lines[y], account) {
			f.tap(utf8.RuneCountInString(lines[y][:at]), y)
			f.settle()
			return
		}
	}
	f.t.Fatalf("no entry for %s", account)
}

func setOf(f *fixture, path, revision string) api.FilesSecuritySet {
	return api.FilesSecuritySet{FilesAt: api.FilesAt{Root: f.disk.root}, Entries: []api.SecurityEntry{{Path: path, Revision: revision}}}
}

func TestSecurityOfAFolder(t *testing.T) {
	f := windowsOpened(t, 100)
	s := secured(f)
	f.permitting("docs/")
	f.see("Permissions docs", `OFFICE-PC\dev`, "□ Read-only", "only files in it", "only what is in it", "Special ▾", "inherited",
		"■ Inherit from the folder above", "□ Also everything inside")
	f.gone("Group", "stays as it is", "Asks for sudo")
	f.snapshot("security")
	f.click("□ Read-only")
	f.click("deny")     // of the guest
	f.click("Modify ▾") // to Full
	f.click("Special ▾")
	f.click("■ Inherit from")
	f.see("What came from there stays", "kept")
	f.click("□ Also everything")
	f.click("□ Inherit from") // back to what stays, for there is more inside
	f.see("▣ stays as it is", "▣ Hidden")
	f.gone("kept")
	f.removeEntry(`OFFICE-PC\dev`)
	want := setOf(f, "docs", "r1")
	if len(s.asked) > 0 {
		t.Fatal("changed before Apply")
	}
	f.click("Apply")
	f.see("Permissions changed")
	want.Set, want.Inside = []string{api.AttributeReadOnly}, true
	want.Remove = [][]byte{[]byte("own"), []byte("guest"), []byte("special")}
	want.Add = []api.AccessNew{{Account: `sid of OFFICE-PC\guest`, Level: api.AccessFull, Scope: api.ScopeFiles | api.ScopeNotHere},
		{Account: `sid of BUILTIN\Users`, Level: api.AccessRead, Scope: api.ScopeEverything}}
	s.want(t, want)
}

func TestSecurityWithTheKeyboard(t *testing.T) {
	f := windowsOpened(t, 100)
	s := secured(f)
	f.permitting(mainGo)
	f.gone("Also everything inside", "special")
	back := tea.Key{Code: tea.KeyTab, Mod: tea.ModShift}
	f.press(tab)
	f.space(1) // read-only
	f.press(tab, tab, tab, tab, tab)
	f.space(1)                 // removes the only own entry
	f.type_(`OFFICE-PC\build`) // the field has the keyboard now
	f.press(enter)             // adds it
	f.see(`OFFICE-PC\build`, "Read ▾")
	f.press(back, back) // its level
	f.space(1)
	f.press(back)
	f.space(1)
	f.see("deny", "Modify ▾")
	f.press(tab, tab, tab, tab, tab)
	f.space(1) // takes nothing over any more
	f.press(tea.Key{Code: tea.KeyEnter, Mod: tea.ModCtrl})
	f.see("Permissions changed")
	want := setOf(f, mainGo, "plain")
	want.Set, want.Inherit, want.Remove = []string{api.AttributeReadOnly}, api.InheritOff, [][]byte{[]byte("own of a file")}
	want.Add = []api.AccessNew{{Account: `OFFICE-PC\build`, Deny: true, Level: api.AccessModify, Scope: api.ScopeEverything}}
	s.want(t, want)
}

func TestSecurityOfSeveral(t *testing.T) {
	f := windowsOpened(t, 100)
	s := secured(f)
	f.ctrlClick("docs/")
	f.ctrlClick("notes.txt")
	f.press(keyM)
	f.choose("Permissions")
	f.see("2 entries", "different, stays as it is", "▣ Hidden", "▣ The lists differ.", `OFFICE-PC\dev`, "inherited")
	f.gone("guest", "CREATOR")
	f.snapshot("security_several")
	f.click("▣ Hidden")
	f.click("Full ▾")
	f.click("Apply")
	want := setOf(f, "docs", "r1")
	want.Entries = append(want.Entries, api.SecurityEntry{Path: "notes.txt", Revision: "r2"})
	want.Set, want.Remove = []string{api.AttributeHidden}, [][]byte{[]byte("own")}
	want.Add = []api.AccessNew{{Account: `sid of OFFICE-PC\dev`, Level: api.AccessRead, Scope: api.ScopeEverything}}
	s.want(t, want)
}

func TestSecurityInTheNarrowView(t *testing.T) {
	f := windowsOpened(t, 45)
	s := secured(f)
	f.permitting("docs/")
	f.see("guest", "Administra", "inherited", "Cancel", "Apply")
	f.gone(`OFFICE-PC\guest`) // only what tells it from others has room
	f.snapshot("security_narrow")
	f.click("User or group")
	f.type_("Users")
	f.click(" Add ")
	f.see("Read ▾")
	f.click("Apply")
	want := setOf(f, "docs", "r1")
	want.Add = []api.AccessNew{{Account: "Users", Level: api.AccessRead, Scope: api.ScopeEverything}}
	s.want(t, want)
}

func TestSecurityWithoutAList(t *testing.T) {
	f := windowsOpened(t, 100)
	s := secured(f)
	f.permitting("open.txt")
	f.see("There is no list, so everybody may do everything.")
	f.press(esc)
	f.permitting("empty.txt")
	f.see("The list is empty, so nobody has access.")
	f.click("Apply")
	f.gone("Permissions empty.txt")
	s.want(t)
}

// What is typed for the list does not get lost, and a refusal keeps what was chosen.
func TestSecurityKeepsWhatWasTyped(t *testing.T) {
	f := windowsOpened(t, 100)
	s := secured(f)
	f.permitting(mainGo)
	f.click("User or group")
	f.type_("nobody")
	f.click("Apply")
	f.see("Added to the list.", "Read ▾")
	if len(s.asked) > 0 {
		t.Error("went along without a look")
	}
	s.refuse = api.CodeInvalid
	f.click("Apply")
	f.see("Permissions main.go", "refused.", "nobody")
	s.refuse = ""
	s.results = []api.FileJob{{Done: true, LeftCount: 1, Left: []api.FileLeft{{Name: mainGo, Reason: "it has changed since"}}}}
	f.click("Apply")
	f.see("Not changed", mainGo+": it has changed since")
	if len(s.asked) != 2 {
		t.Errorf("asked %d times", len(s.asked))
	}
}

func TestSecurityOfALinkItself(t *testing.T) {
	f := windowsOpened(t, 100)
	s := secured(f)
	f.permitting("current")
	f.click("□ Hidden")
	f.click("Apply")
	want := setOf(f, "current", "plain")
	want.Set = []string{api.AttributeHidden}
	s.want(t, want)
}

// Names come from the machine and may hold anything.
func TestSecurityCleansNames(t *testing.T) {
	f := windowsOpened(t, 100)
	s := secured(f)
	s.lists[1][0].Account = "bad\x1b[31m\u202ename"
	s.is[mainGo] = api.EntrySecurity{Kind: api.FileKindFile, Revision: "r", Owner: "ow\x1b[2Jner", Inherits: true, List: 1}
	f.permitting(mainGo)
	f.see("bad[31mname", "ow[2Jner")
}

func TestSecurityOnAnOlderServer(t *testing.T) {
	f := windowsOpened(t, 100, proto.CapFilesSecurity)
	f.permitting(mainGo)
	f.see("Update needed")
}
