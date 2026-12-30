package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
	"golang.org/x/sys/windows"
)

// anonymous is a group that no folder of a test gives anything to.
const anonymous = "S-1-5-7"

func forAnonymous(level winacl.Level, deny bool) winacl.Entry {
	return winacl.Entry{SID: anonymous, Deny: deny, Mask: level.Mask(deny), Scope: winacl.Everything}
}

// secured is a fresh folder with "top", which holds files, a folder, a symlink and a junction, and with "out" beside it.
func secured(t *testing.T) (dir string, way *Access) {
	t.Helper()
	dir = t.TempDir()
	t.Cleanup(func() { // whatever a test leaves, the folder can go
		if out, err := exec.Command("icacls", dir, "/reset", "/T", "/C", "/Q").CombinedOutput(); err != nil {
			t.Logf("icacls: %v\n%s", err, out)
		}
	})
	for _, name := range []string{"top/one", "top/sub/deep", "out/kept"} {
		put(t, dir, name, "x")
	}
	symlink(t, filepath.Join("..", "out", "kept"), filepath.Join(dir, "top", "link"))
	junction(t, filepath.Join(dir, "out"), filepath.Join(dir, "top", "way"))
	return dir, accessTo(t, open(t, dir))
}

func junction(t *testing.T, target, name string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", name, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v\n%s", err, out)
	}
}

func accessTo(t *testing.T, tree *Tree) *Access {
	t.Helper()
	a, err := tree.Access(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// stored is owner and list as Windows itself writes them, of what a link leads to.
func stored(t *testing.T, name string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(name, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(name, err)
	}
	return sd.String()
}

func setStored(t *testing.T, name, text string) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(text)
	if err != nil {
		t.Fatal(err)
	}
	list, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(name, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, list, nil); err != nil {
		t.Fatal(err)
	}
}

func marksOf(t *testing.T, name string) uint32 {
	t.Helper()
	at, err := windows.UTF16PtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	bits, err := windows.GetFileAttributes(at)
	if err != nil {
		t.Fatal(name, err)
	}
	return bits & (windows.FILE_ATTRIBUTE_READONLY | windows.FILE_ATTRIBUTE_HIDDEN | windows.FILE_ATTRIBUTE_SYSTEM)
}

func TestSecurityOfAFileAndAFolder(t *testing.T) {
	dir, way := secured(t)
	for _, rel := range []string{"top/one", "top/sub"} {
		name := filepath.Join(dir, filepath.FromSlash(rel))
		all, _, err := ReadSecurity(t.Context(), way, []string{rel})
		if err != nil || all[0].Err != nil {
			t.Fatal(err, all[0].Err)
		}
		o := SecurityOrder{Entries: seenNow(t, way, rel), Change: winacl.Change{
			Set: fsys.ReadOnly | fsys.HiddenEntry, Add: []winacl.Entry{forAnonymous(winacl.Modify, true)}}}
		if left := secure(t, way, o); len(left) > 0 {
			t.Fatalf("%s: %+v", rel, left)
		}
		if marksOf(t, name) != windows.FILE_ATTRIBUTE_READONLY|windows.FILE_ATTRIBUTE_HIDDEN {
			t.Errorf("%s has the attributes %x", rel, marksOf(t, name))
		}
		wantEntries(t, way, anonymous, map[string]string{rel: "deny modify", "top": ""})
		o = SecurityOrder{Entries: seenNow(t, way, rel), Change: winacl.Change{
			Clear: fsys.ReadOnly | fsys.HiddenEntry, Remove: []winacl.Entry{forAnonymous(winacl.Modify, true)}}}
		if left := secure(t, way, o); len(left) > 0 {
			t.Fatalf("%s: %+v", rel, left)
		}
		after, _, err := ReadSecurity(t.Context(), way, []string{rel})
		if err != nil || !winacl.Same(after[0].Security, all[0].Security) || marksOf(t, name) != 0 {
			t.Errorf("%s has %+v, before %+v, %v", rel, after[0].Entries, all[0].Entries, err)
		}
	}
}

func TestSecurityPassesOn(t *testing.T) {
	dir, way := secured(t)
	out, kept := stored(t, filepath.Join(dir, "out")), stored(t, filepath.Join(dir, "out", "kept"))
	o := SecurityOrder{Entries: seenNow(t, way, "top"), Change: winacl.Change{Add: []winacl.Entry{forAnonymous(winacl.Read, false)}}}
	if left := secure(t, way, o); len(left) > 0 {
		t.Fatalf("%+v", left)
	}
	wantEntries(t, way, anonymous, map[string]string{"top": "read", "top/one": "inherited read", "top/sub": "inherited read",
		"top/sub/deep": "inherited read", "top/link": "", "top/way": ""})
	// What came from the folder stays there when it is not taken over any more.
	o = SecurityOrder{Entries: seenNow(t, way, "top/sub"), Change: winacl.Change{Inherit: winacl.OffCopy}}
	if left := secure(t, way, o); len(left) > 0 {
		t.Fatalf("%+v", left)
	}
	wantEntries(t, way, anonymous, map[string]string{"top/sub": "read", "top/sub/deep": "inherited read"})
	var last TransferState
	o = SecurityOrder{Entries: seenNow(t, way, "top"), Inside: true, Change: winacl.Change{Set: fsys.HiddenEntry}}
	if left, err := ChangeSecurity(t.Context(), way, o, func(s TransferState) { last = s }); err != nil || len(left) > 0 || last.Done.Entries != 4 {
		t.Errorf("%+v %v %+v", left, err, last)
	}
	if marksOf(t, filepath.Join(dir, "top", "sub", "deep")) != windows.FILE_ATTRIBUTE_HIDDEN {
		t.Error("the deep file shows")
	}
	if stored(t, filepath.Join(dir, "out")) != out || stored(t, filepath.Join(dir, "out", "kept")) != kept || marksOf(t, filepath.Join(dir, "out")) != 0 {
		t.Error("a link was followed")
	}
}

func TestSecurityOfLinksThemselves(t *testing.T) {
	dir, way := secured(t)
	out, kept := stored(t, filepath.Join(dir, "out")), stored(t, filepath.Join(dir, "out", "kept"))
	o := SecurityOrder{Entries: seenNow(t, way, "top/link", "top/way"), Inside: true, Change: winacl.Change{
		Set: fsys.HiddenEntry, Add: []winacl.Entry{forAnonymous(winacl.Read, false)}}}
	if left := secure(t, way, o); len(left) > 0 {
		t.Fatalf("%+v", left)
	}
	wantEntries(t, way, anonymous, map[string]string{"top/link": "read", "top/way": "read", "out": "", "out/kept": ""})
	if stored(t, filepath.Join(dir, "out")) != out || stored(t, filepath.Join(dir, "out", "kept")) != kept || marksOf(t, filepath.Join(dir, "out", "kept")) != 0 {
		t.Error("a link was followed")
	}
	if _, err := way.tree.security("top/way/kept"); !errors.Is(err, ErrLink) {
		t.Errorf("behind a junction: %v", err)
	}
}

func TestSecurityLeavesWhatChangedSince(t *testing.T) {
	dir, way := secured(t)
	name := filepath.Join(dir, "top", "one")
	o := SecurityOrder{Entries: seenNow(t, way, "top/one"), Change: winacl.Change{Set: fsys.HiddenEntry}}
	if out, err := exec.Command("icacls", name, "/grant", "*"+anonymous+":R").CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v\n%s", err, out)
	}
	before := stored(t, name)
	if left := secure(t, way, o); len(left) != 1 || !errors.Is(left[0].Err, ErrSince) {
		t.Errorf("%+v", left)
	}
	o.Entries = seenNow(t, way, "top/one")
	late := watched{way, func(string) {
		if err := os.Chmod(name, 0o444); err != nil {
			t.Error(err)
		}
	}}
	if left := secure(t, late, o); len(left) != 1 || !errors.Is(left[0].Err, ErrSince) {
		t.Errorf("%+v", left)
	}
	if stored(t, name) != before || marksOf(t, name) != windows.FILE_ATTRIBUTE_READONLY {
		t.Error("it was changed")
	}
}

// The owner may always give out rights, but nothing else that the list does not allow. That holds for an administrator
// too as long as nothing uses the privileges.
func TestSecurityWithoutTheRights(t *testing.T) {
	dir, way := secured(t)
	name := filepath.Join(dir, "top", "one")
	setStored(t, name, "D:P(A;;FR;;;WD)")
	before := stored(t, name)
	o := SecurityOrder{Entries: seenNow(t, way, "top/one"), Change: winacl.Change{
		Set: fsys.HiddenEntry, Add: []winacl.Entry{forAnonymous(winacl.Read, false)}}}
	if left := secure(t, way, o); len(left) != 1 || !errors.Is(left[0].Err, fs.ErrPermission) {
		t.Errorf("%+v", left)
	}
	if stored(t, name) != before || marksOf(t, name) != 0 {
		t.Error("it was changed")
	}
}

// Only an administrator with all rights gives an entry to somebody else.
func TestSecurityOwner(t *testing.T) {
	const system = "S-1-5-18"
	dir, way := secured(t)
	name := filepath.Join(dir, "top", "one")
	before, elevated := stored(t, name), windows.GetCurrentProcessToken().IsElevated()
	left := secure(t, way, SecurityOrder{Entries: seenNow(t, way, "top/one"), Change: winacl.Change{Owner: system}})
	is, err := way.tree.security("top/one")
	if err != nil {
		t.Fatal(err)
	}
	if elevated && (len(left) > 0 || is.Owner != system) {
		t.Errorf("%+v, it belongs to %s", left, is.Owner)
	}
	if !elevated && (len(left) != 1 || !errors.Is(left[0].Err, fs.ErrPermission) || stored(t, name) != before) {
		t.Errorf("%+v, it belongs to %s", left, is.Owner)
	}
}

func TestSecurityStops(t *testing.T) {
	dir, way := secured(t)
	ctx, stop := context.WithCancel(t.Context())
	first := watched{way, func(string) { stop() }}
	o := SecurityOrder{Entries: seenNow(t, way, "top"), Inside: true, Change: winacl.Change{Set: fsys.HiddenEntry}}
	if _, err := ChangeSecurity(ctx, first, o, func(TransferState) {}); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if marksOf(t, filepath.Join(dir, "top", "sub", "deep")) != 0 {
		t.Error("went on after the stop")
	}
}

func TestNoLinkComesBetweenASecurityChange(t *testing.T) {
	swapped(t, func(tr *Tree) func() {
		way := accessTo(t, tr)
		o := SecurityOrder{Entries: seenNow(t, way, "d", "d/a"), Inside: true, Change: winacl.Change{
			Set: fsys.HiddenEntry, Add: []winacl.Entry{forAnonymous(winacl.Full, true)}}}
		out := filepath.Join(filepath.Dir(tr.dir), "out")
		all := func() (text string) {
			for _, name := range []string{out, filepath.Join(out, "a"), filepath.Join(out, "kept")} {
				text += stored(t, name) + "\n"
			}
			return text
		}
		before := all()
		return func() {
			_, _ = ChangeSecurity(t.Context(), way, o, func(TransferState) {})
			if after := all(); after != before {
				t.Errorf("the outside has\n%s, before\n%s", after, before)
			}
		}
	})
}
