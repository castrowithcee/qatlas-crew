package files

import (
	"encoding/json"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

var (
	backTab   = tea.Key{Code: tea.KeyTab, Mod: tea.ModShift}
	backspace = tea.Key{Code: tea.KeyBackspace}
)

// numbering goes from the first switch, which has the keyboard, to the number behind the last one, and clears it.
func (f *fixture) numbering() {
	f.t.Helper()
	for range 9 {
		f.press(tab)
	}
	for range 4 {
		f.press(backspace)
	}
}

func set(path string, change *api.ModeChange) api.FilesPermissionsSet {
	return api.FilesPermissionsSet{Paths: []string{path}, Folders: change, Files: change}
}

func TestPermissionsByNumber(t *testing.T) {
	for typed, want := range map[string]*api.ModeChange{"755": bits(0o111, 0), "0755": bits(0o111, 0), "400": bits(0, 0o244)} {
		f := opened(t, 100, 30, demo())
		p := permitted(f)
		f.permitting(mainGo)
		f.numbering()
		f.type_(typed)
		f.press(enter)
		f.gone("As a number")
		w := set(mainGo, want)
		w.FilesAt.Root = f.disk.root
		p.want(t, w)
	}
}

func TestPermissionsByAWrongNumber(t *testing.T) {
	for typed, why := range map[string]string{"": "Type three digits", "75": "Type three digits", "758": "Type three digits",
		"2755": "Setuid, setgid and sticky stay"} {
		f := opened(t, 100, 30, demo())
		p := permitted(f)
		f.permitting(mainGo)
		f.numbering()
		f.type_(typed)
		if typed != "" {
			f.see(why)
		}
		f.press(enter)
		f.see("Permissions main.go")
		if len(p.asked) != 0 {
			t.Errorf("%q was applied", typed)
		}
	}
}

func TestPermissionsNumberFollowsTheSwitches(t *testing.T) {
	f := opened(t, 100, 30, demo())
	permitted(f)
	f.permitting("docs/")
	f.see("755", "Setgid stays as it is.")
	f.space(1) // the owner may not read any more
	f.see("355")
	f.numbering()
	f.type_("700")
	f.see("■", "700", "Setgid stays as it is.")
}

func TestPermissionsOfSeveralByNumber(t *testing.T) {
	f, _ := two(t)
	p := permitted(f)
	f.ctrlClick("current")
	f.ctrlClick("docs/")
	f.press(keyM)
	f.choose("Permissions")
	f.click("Also everything inside")
	f.see("▣ stays as it is")
	f.press(backTab) // from the box to the number
	f.type_("750")
	f.click("Apply")
	want := api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: f.disk.root}, Paths: p.asked[0].Paths, Inside: true,
		Folders: bits(0o750, 0o027), Files: bits(0o640, 0o026)}
	p.want(t, want)
}

func TestPermissionsShowAccountsWithoutTyping(t *testing.T) {
	f := opened(t, 100, 30, demo())
	p := permitted(f)
	f.permitting(mainGo)
	f.gone("proxy")
	f.press(backTab, backTab) // the field of the owner
	f.see(" bob ", " proxy ", " root ")
	f.click(" proxy ")
	f.gone(" bob ")
	f.press(tab) // to the field of the group
	f.see(" team ")
	for range 4 {
		f.press(backspace)
	}
	f.type_("1234")
	f.gone(" team ")
	f.click("Apply")
	want := api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: f.disk.root}, Paths: []string{mainGo}, Owner: "proxy",
		Group: "1234", Folders: bits(0, 0), Files: bits(0, 0)}
	p.want(t, want)
}

// A server that cannot name them, such as an older one on Windows, leaves the fields as they are, without a word.
func TestPermissionsWithoutAccounts(t *testing.T) {
	f := opened(t, 100, 30, demo())
	permitted(f)
	f.server.Answer(api.MethodFilesPermissionsAccounts, func(json.RawMessage) (any, string) { return nil, api.CodeInvalid })
	f.permitting(mainGo)
	f.press(backTab, backTab)
	f.gone(" bob ", "refused")
}

func TestSecurityShowsAccounts(t *testing.T) {
	f := windowsOpened(t, 100)
	s := secured(f)
	f.permitting("docs/")
	f.gone(" proxy ")
	f.click(`OFFICE-PC\dev`)
	f.see(" proxy ", " team ")
	f.press(tea.Key{Code: tea.KeyEnd})
	for range len(`OFFICE-PC\dev`) {
		f.press(backspace)
	}
	f.type_("BO")
	f.gone(" proxy ")
	f.click(" bob ")
	f.click("User or group")
	f.see(" proxy ")
	f.click(" proxy ")
	f.click(" Add ")
	f.click("Apply")
	want := setOf(f, "docs", "r1")
	want.Owner = "bob"
	want.Add = []api.AccessNew{{Account: "proxy", Level: api.AccessRead, Scope: api.ScopeEverything}}
	s.want(t, want)
}
