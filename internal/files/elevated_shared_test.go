//go:build unix

package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/testutil/rootsftp"
)

// guarded says which folders below base Guard names for the ways, and why.
func guarded(t *testing.T, e *Elevated, base string, ways ...Way) (out []string) {
	t.Helper()
	err := e.Guard(t.Context(), ways...)
	var shared *SharedError
	if err != nil && !errors.As(err, &shared) {
		t.Fatal(err)
	}
	if shared == nil {
		return nil
	}
	for _, one := range shared.Folders {
		rel, err := filepath.Rel(base, one.Dir)
		none(t, err)
		out = append(out, rel+" "+one.Why)
	}
	return out
}

// owned is asRoot after others was given some entries, whose user has the number 33.
func owned(t *testing.T, names ...string) (e *Elevated, base string) {
	t.Helper()
	_, base = asRoot(t)
	for _, name := range names {
		none(t, rootsftp.Give(base, filepath.Join(base, name), rootsftp.Others, 0))
	}
	return serve(t, base), base
}

// Each folder on the way counts by its owner, its permissions and who is in its group.
func TestGuardFindsWhereOthersMayWrite(t *testing.T) {
	alone := func(context.Context, int) bool { return false }
	several := func(_ context.Context, gid int) bool { return gid == 44 }
	for name, one := range map[string]struct {
		mode   fs.FileMode
		given  string // to others
		group  func(context.Context, int) bool
		way    string
		follow bool
		want   []string
	}{
		"only root and the user":        {mode: 0o755, group: several, way: "root/e/f"},
		"everyone":                      {mode: 0o777, group: alone, way: "root/e/f", want: []string{"root/e everyone"}},
		"everyone, and nothing there":   {mode: 0o777, group: alone, way: "root/e/new", want: []string{"root/e everyone"}},
		"everyone, and all below":       {mode: 0o777, group: alone, way: "root/e/none/new", want: []string{"root/e everyone"}},
		"everyone, but it stays closed": {mode: 0o777, group: alone, way: "root/e"},
		"everyone, and it gets entries": {mode: 0o777, group: alone, way: "root/e", follow: true, want: []string{"root/e everyone"}},
		"a group of the user alone":     {mode: 0o775, group: alone, way: "root/e/f"},
		"a group with others":           {mode: 0o775, group: several, way: "root/e/f", want: []string{"root/e group"}},
		"a folder of others":            {mode: 0o755, group: alone, given: "root/e", way: "root/e/f", want: []string{"root/e owner"}},
		"sticky":                        {mode: 0o777 | fs.ModeSticky, group: several, given: "out", way: "root/e/new"},
		"sticky, an entry of others":    {mode: 0o777 | fs.ModeSticky, group: alone, given: "root/e/f", way: "root/e/f", want: []string{"root/e entry"}},
		"sticky, a link of others":      {mode: 0o777 | fs.ModeSticky, group: alone, given: "root/e/on", way: "root/e/on/kept", want: []string{"root/e entry"}},
		"sticky, and closed to others":  {mode: 0o755 | fs.ModeSticky, group: alone, given: "root/e/f", way: "root/e/f"},
		"sticky, of others":             {mode: 0o777 | fs.ModeSticky, group: alone, given: "root/e", way: "root/e/new", want: []string{"root/e owner"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, base := asRoot(t)
			symlink(t, "../../out", filepath.Join(base, "root/e/on"))
			none(t, rootsftp.Give(base, filepath.Join(base, "root/e"), uint32(os.Getuid()), 44))
			if one.given != "" {
				none(t, rootsftp.Give(base, filepath.Join(base, one.given), rootsftp.Others, 0))
			}
			none(t, os.Chmod(filepath.Join(base, "root/e"), one.mode))
			if one.mode&fs.ModeSticky == 0 && one.given != "root/e/f" { // who a file belongs to counts nowhere else
				none(t, rootsftp.Give(base, filepath.Join(base, "root/e/f"), rootsftp.Others, 0))
			} else if one.given != "root/e/f" {
				none(t, rootsftp.Give(base, filepath.Join(base, "root/e/f"), 0, 0))
			}
			e := serve(t, base)
			e.shared.group = one.group
			if got := guarded(t, e, base, Way{Path: filepath.Join(base, one.way), Follow: one.follow}); !slices.Equal(got, one.want) {
				t.Errorf("got %q, want %q", got, one.want)
			}
		})
	}
}

// All ways and all that a change reaches below them count together, also the folder that holds a link on the way.
func TestGuardNamesAllFoldersOnce(t *testing.T) {
	e, base := owned(t, "root/d/in")
	put(t, base, "root/open/y", "y")
	symlink(t, "../e", filepath.Join(base, "root/open/on"))
	for _, dir := range []string{"root/e", "root/open"} {
		none(t, os.Chmod(filepath.Join(base, dir), 0o777))
	}
	at := func(rel string) string { return filepath.Join(base, rel) }
	all := []Way{{Path: at("root/d"), Deep: true}, {Path: at("root/open/on"), Follow: true}, {Path: at("root/open/y")}}
	if got := guarded(t, e, base, all...); !slices.Equal(got, []string{"root/d/in owner", "root/e everyone", "root/open everyone"}) {
		t.Errorf("%q", got)
	}
	if got := guarded(t, e, base, Way{Path: at("root/d")}, Way{Path: at("root/open/on")}); !slices.Equal(got, []string{"root/open everyone"}) {
		t.Errorf("nothing below, nor behind the link: %q", got)
	}
	e.Confirm([]string{at("root/open"), at("root/e")})
	if got := guarded(t, e, base, all...); !slices.Equal(got, []string{"root/d/in owner"}) {
		t.Errorf("after two were confirmed: %q", got)
	}
	if got := guarded(t, serve(t, base), base, all...); len(got) != 3 {
		t.Errorf("another service knows %q", got)
	}
}

// What a copy replaces counts with all it holds, and what is no path below the folder is not looked at.
func TestWaysOfATransfer(t *testing.T) {
	job, err := NewTransfer(TransferOrder{From: "/a", To: "/b", Into: "to", Paths: []string{"x/y", "../z"}, Taken: Replace})
	none(t, err)
	if want := []Way{{Path: "/b/to", Follow: true}, {Path: "/a/x/y", Deep: true}, {Path: "/b/to/y", Deep: true}}; !slices.Equal(job.Ways(), want) {
		t.Errorf("%+v", job.Ways())
	}
}

// Whatever a change has not asked about before is refused at the call, and changes nothing.
func TestElevatedAccessRefusesSharedFolders(t *testing.T) {
	for name, change := range elevatedChanges(t.Context()) {
		t.Run(name, func(t *testing.T) {
			_, base := asRoot(t)
			for _, dir := range []string{"root/d", "root/d/in"} {
				none(t, rootsftp.Give(base, filepath.Join(base, dir), rootsftp.Others, 0))
			}
			e := serve(t, base)
			before := content(t, base)
			if err := change.more(folderOf(t, e, base)); !errors.Is(err, ErrShared) {
				t.Errorf("%v", err)
			}
			if after := content(t, base); after != before {
				t.Errorf("there is\n%s", after)
			}
			e.Confirm([]string{filepath.Join(base, "root/d"), filepath.Join(base, "root/d/in")})
			none(t, change.more(folderOf(t, e, base)))
		})
	}
}

func TestElevatedSaveAsksFirst(t *testing.T) {
	e, _ := service(t)
	dir, err := filepath.EvalSymlinks(served(t))
	none(t, err)
	none(t, os.Chmod(filepath.Join(dir, "sub"), 0o777))
	c, err := e.Read(dir, "link")
	none(t, err)
	edit := Edit{Text: "new\n", Encoding: c.Encoding, EOL: c.EOL, Revision: c.Revision}
	if _, err := e.Save(dir, "link", edit); !errors.Is(err, ErrShared) || get(t, dir, "sub/a.txt") != "old\r\n" {
		t.Errorf("%v", err)
	}
	e.Confirm([]string{filepath.Join(dir, "sub")})
	if _, err := e.Save(dir, "link", edit); err != nil || get(t, dir, "sub/a.txt") != "new\r\n" {
		t.Errorf("%v", err)
	}
}

func TestHoldsOthers(t *testing.T) {
	const users = "root:x:0:0::/root:/bin/sh\ntoor:x:0:0::/root:/bin/sh\nme:x:1000:1000::/home/me:/bin/sh\nbob:x:1001:1001::/home/bob:/bin/sh\n"
	const groups = "root:x:0:\nme:x:1000:\nbob:x:1001:\nours:x:50:me,root,toor\nteam:x:51:me,bob\ngone:x:52:nobody-knows\nempty:x:53:\n"
	for name, one := range map[string]struct {
		gid  int
		want bool
	}{
		"of root": {0, false}, "of the user": {1000, false}, "the primary group of another user": {1001, true},
		"of the user and root": {50, false}, "with another user": {51, true}, "with somebody unknown": {52, true},
		"without anybody": {53, false}, "unknown": {54, true},
	} {
		if got := holdsOthers(users, groups, one.gid, 1000); got != one.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}

func TestAllListed(t *testing.T) {
	for sources, want := range map[string]bool{
		"": true,
		"passwd: files systemd\ngroup:\tfiles [SUCCESS=merge] systemd # ldap\nhosts: files dns\nnetgroup: nis": true,
		"passwd: files sss\ngroup: files\n":         true,
		"passwd: files\ngroup: files ldap\n":        false,
		"passwd: files winbind\n":                   false,
		"initgroups: files[NOTFOUND = return]nis\n": false,
	} {
		if got := allListed(sources, func() bool { return false }); got != want {
			t.Errorf("%q: %t", sources, got)
		}
	}
	if allListed("passwd: files sss\n", func() bool { return true }) {
		t.Error("a directory may keep some to itself")
	}
}
