//go:build unix

package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/trash"

	"github.com/castrowithcee/qatlas-crew/internal/testutil/rootsftp"
)

func rootBin(base string) string {
	return filepath.Join(rootsftp.Home(base), ".local", "share", "Trash")
}

func TestElevatedTrash(t *testing.T) {
	ownTrash(t)
	e, base := asRoot(t)
	root := filepath.Join(base, "root")
	f := folderOf(t, e, base)
	wantBinned(t, e, 0)
	none(t, errorsOf(f.Trash(t.Context(), []string{"d/a", "d/in", "way"}))...)
	all := wantBinned(t, e, 3)
	at := map[string]Trashed{}
	for _, one := range all {
		if !one.Root || one.From != filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(one.From, root+"/"))) {
			t.Errorf("%+v", one)
		}
		at[one.Name] = one
	}
	if own, err := ListTrash(t.Context()); err != nil || slices.ContainsFunc(own, func(o Trashed) bool { return o.Root }) {
		t.Errorf("%+v, %v", own, err)
	}
	// An entry goes back to the place that was shown, or beside what is there.
	none(t, os.Chmod(filepath.Join(root, "d"), 0o755))
	put(t, root, "d/a", "new")
	none(t, os.Chmod(filepath.Join(root, "d"), 0o555))
	wrong := at["a"].Shown
	wrong.From = filepath.Join(root, "e", "a")
	if _, err := e.Restore(t.Context(), wrong); !errors.Is(err, ErrBinned) {
		t.Error(err)
	}
	if beside, err := e.Restore(t.Context(), at["a"].Shown); err != nil || beside != filepath.Join(root, "d", "a 2") || get(t, root, "d/a 2") != "a" {
		t.Errorf("%q, %v", beside, err)
	}
	if beside, err := e.Restore(t.Context(), at["in"].Shown); err != nil || beside != "" || get(t, root, "d/in/x") != "x" {
		t.Errorf("%q, %v", beside, err)
	}
	each(t, ErrBinned, e.Erase(t.Context(), []Shown{at["a"].Shown, {ID: "none"}})...)
	none(t, e.Erase(t.Context(), []Shown{at["way"].Shown})...)
	wantBinned(t, e, 0)
	untouched(t, filepath.Join(base, "out"))
	if got := content(t, rootBin(base)); got != "files\ninfo" {
		t.Errorf("left\n%s", got)
	}
}

func TestElevatedRestoreFollowsNoLink(t *testing.T) {
	e, base := asRoot(t)
	root := filepath.Join(base, "root")
	put(t, base, "out/in/y", "y")
	f := folderOf(t, e, base)
	none(t, errorsOf(f.Trash(t.Context(), []string{"d/in/x"}))...)
	one := wantBinned(t, e, 1)[0]
	none(t, os.Rename(filepath.Join(root, "d"), filepath.Join(root, "was")))
	if _, err := e.Restore(t.Context(), one.Shown); !errors.Is(err, ErrNoFolder) {
		t.Error(err)
	}
	symlink(t, "../out", filepath.Join(root, "d"))
	if _, err := e.Restore(t.Context(), one.Shown); !errors.Is(err, ErrLink) {
		t.Error(err)
	}
	for n := 1; n < 40; n++ { // a link that comes at any later moment
		none(t, os.Remove(filepath.Join(root, "d")), os.Rename(filepath.Join(root, "was"), filepath.Join(root, "d")))
		step := 0
		setFault(t, func(string) error {
			if step++; step == n {
				none(t, os.Rename(filepath.Join(root, "d"), filepath.Join(root, "was")))
				symlink(t, "../out", filepath.Join(root, "d"))
			}
			return nil
		})
		_, err := e.Restore(t.Context(), one.Shown)
		setNoFault()
		if names(t, filepath.Join(base, "out", "in"))[0] != "y" || len(names(t, filepath.Join(base, "out", "in"))) != 1 {
			t.Fatalf("a link before call %d led it out", n)
		}
		if err == nil {
			return
		}
	}
	t.Error("it never came back")
}

// Others prepare a trash on a disk: it is not that of root, or it holds what leads elsewhere.
func TestElevatedTrashThatOthersPrepared(t *testing.T) {
	e, base := asRoot(t)
	disk := filepath.Join(base, rootsftp.Disk)
	put(t, disk, "d/a", "a")
	put(t, disk, "d/b", "b")
	put(t, disk, "sub/kept", "kept")
	folder := func() *ElevatedFolder {
		f, err := e.Folder(t.Context(), disk)
		none(t, err)
		return f
	}
	refused := func(why string) {
		t.Helper()
		out := folder().Trash(t.Context(), []string{"d/a"})
		if !errors.Is(out[0].Err, ErrNoTrash) || !errors.Is(out[0].Err, trash.ErrForeign) || get(t, disk, "d/a") != "a" {
			t.Errorf("%s: %v", why, out[0].Err)
		}
		wantBinned(t, e, 0)
	}
	bin := filepath.Join(disk, ".Trash-0")
	put(t, bin, "files/x", "x")
	put(t, bin, "info/x.trashinfo", "[Trash Info]\nPath=sub/x\nDeletionDate=2026-01-01T00:00:00\n")
	refused("it belongs to somebody else")
	none(t, os.RemoveAll(bin))
	symlink(t, "sub", bin)
	refused("it is a link")
	none(t, os.Remove(bin), os.Chmod(disk, 0o777))
	e.Confirm([]string{disk})
	refused("anybody can put another one there")
	none(t, os.Chmod(disk, 0o755))

	none(t, errorsOf(folder().Trash(t.Context(), []string{"d/a", "d/b"}))...)
	wantBinned(t, e, 2)
	none(t, os.Chmod(disk, 0o777))
	wantBinned(t, e, 0)
	none(t, os.Chmod(disk, 0o755))

	// What it says about the origin leads out of the disk, or the entry itself does.
	symlink(t, "../../../out", filepath.Join(bin, "files", "leads"))
	put(t, bin, "files/holds/in/deep", "deep")
	symlink(t, "../../../../../out", filepath.Join(bin, "files", "holds", "in", "leads"))
	for name, from := range map[string]string{"a": "../root/e/a", "b": filepath.Join(base, "root", "e", "b"), "leads": "sub/leads", "holds": "sub/holds"} {
		none(t, os.RemoveAll(filepath.Join(bin, "info", name+".trashinfo")))
		put(t, bin, "info/"+name+".trashinfo", "[Trash Info]\nPath="+from+"\nDeletionDate=2026-01-01T00:00:00\n")
	}
	var which []Shown
	for _, one := range wantBinned(t, e, 4) {
		which = append(which, one.Shown)
		if one.From != "" && filepath.Dir(one.From) == filepath.Join(disk, "sub") {
			continue
		}
		if _, err := e.Restore(t.Context(), one.Shown); !errors.Is(err, ErrNoOrigin) {
			t.Errorf("%+v: %v", one, err)
		}
	}
	none(t, e.Erase(t.Context(), which)...)
	untouched(t, filepath.Join(base, "out"))
	wantContent(t, disk, ".Trash-0", ".Trash-0/files", ".Trash-0/info", "d", "sub", "sub/kept=kept")
}

// Each call of the kit in turn finds a link in the place of a folder that is deleted from the trash of root.
func TestElevatedEraseFollowsNoLink(t *testing.T) {
	for n, swapped := 1, true; swapped; n++ {
		e, base := asRoot(t)
		put(t, base, "out/x", "outside")
		put(t, base, "root/d/in/deep/x", "x")
		none(t, errorsOf(folderOf(t, e, base).Trash(t.Context(), []string{"d"}))...)
		one := wantBinned(t, e, 1)[0]
		in := filepath.Join(rootBin(base), "files", "d", "in")
		step := 0
		swapped = false
		setFault(t, func(string) error {
			if step++; step == n {
				swapped = true
				if os.Rename(in, in+"-was") == nil {
					symlink(t, filepath.Join(base, "out"), in)
				}
			}
			return nil
		})
		e.Erase(t.Context(), []Shown{one.Shown})
		setNoFault()
		if got := names(t, filepath.Join(base, "out")); len(got) != 2 {
			t.Fatalf("a link before call %d led it out: %q", n, got)
		}
	}
}

func TestMountsOfOthers(t *testing.T) {
	for line, others := range map[string]bool{
		"/dev/sda1 /mnt ext4 rw 0 0":                                         false,
		"me@host: /home/me/far fuse.sshfs rw,user_id=1000,group_id=1000 0 0": true,
		"/dev/sdb1 /mnt/usb fuseblk rw,user_id=0,group_id=0,allow_other 0 0": false,
		"what /mnt/what fuse.what rw 0 0":                                    true,
		"":                                                                   false,
	} {
		if byOthers(line) != others {
			t.Errorf("%q: %v", line, !others)
		}
	}
	for _, c := range []struct {
		mode fs.FileMode
		gid  int
		want bool
	}{{0o755, 5, true}, {0o775, 5, false}, {0o775, 0, true}, {0o757, 0, false}, {0o777 | fs.ModeSticky, 5, true}} {
		if info := infoWith(c.mode, c.gid); closed(info) != c.want {
			t.Errorf("%+v", c)
		}
	}
}

func infoWith(mode fs.FileMode, gid int) fsys.Info {
	return fsys.Info{Mode: mode | fs.ModeDir, GID: gid}
}
