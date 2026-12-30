package scenario

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/treediff"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/compare"
	manager "github.com/castrowithcee/qatlas-crew/internal/client/machines"
)

// wantFile checks the content of a file on the other machine.
func wantFile(t *testing.T, path, content string) {
	t.Helper()
	if b, err := os.ReadFile(path); err != nil || string(b) != content {
		t.Errorf("%s: %q, %v, want %q", path, b, err, content)
	}
}

func wantGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s is still there: %v", path, err)
	}
}

func sshCopy(c *sshClient, far *machine) {
	t := c.t
	far.write("work/copy/from/a.txt", []byte("alpha"))
	far.write("work/copy/to/.keep", nil)
	work := filepath.Join(far.root, "work", "copy")
	var started api.FilesCopying
	c.call(api.MethodFilesCopy, api.FilesCopy{FilesAt: api.FilesAt{Root: work, Path: "to"},
		From: api.FilesAt{Root: work}, Paths: []string{"from/a.txt"}}, &started)
	var state api.FileJob
	c.wait("the copy", func() bool {
		c.call(api.MethodFilesJobRead, api.FileJobRef{Job: started.Job}, &state)
		return state.Done
	})
	copied := filepath.Join(work, "to", "a.txt")
	wantFile(t, copied, "alpha")
	if state.Failed || state.Undo == "" {
		t.Fatalf("copy: %+v", state)
	}
	var undone api.FilesUndone
	c.call(api.MethodFilesUndo, api.FilesUndo{Undo: state.Undo, Delete: true}, &undone)
	wantGone(t, copied)
	wantFile(t, filepath.Join(work, "from", "a.txt"), "alpha")
}

// sshTrash deletes an entry with a name of its own and restores it, so that no trash keeps anything. On macOS the
// trash can be that of the person, which is never emptied.
func sshTrash(c *sshClient, far *machine) {
	t := c.t
	name := "qcrew-scenario-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	far.write("work/trash/"+name, []byte("thrown away"))
	work := filepath.Join(far.root, "work", "trash")
	var trashed api.FilesTrashed
	c.call(api.MethodFilesTrash, api.FilesTrash{FilesAt: api.FilesAt{Root: work}, Paths: []string{name}}, &trashed)
	if len(trashed.Entries) != 1 || trashed.Entries[0].Status != api.FileTrashed {
		t.Fatalf("trash: %+v", trashed)
	}
	wantGone(t, filepath.Join(work, name))
	if runtime.GOOS == "linux" {
		wantFile(t, filepath.Join(far.root, "data", "Trash", "files", name), "thrown away")
	}
	var list api.Trash
	c.call(api.MethodTrashList, api.TrashList{}, &list)
	at := slices.IndexFunc(list.Entries, func(e api.TrashEntry) bool { return e.Name == name })
	if at < 0 {
		t.Fatalf("not in the trash: %+v", list.Entries)
	}
	var restored api.TrashOutcome
	c.call(api.MethodTrashRestore, api.TrashRestore{TrashEntryAt: list.Entries[at].TrashEntryAt}, &restored)
	if restored.Status != api.FileRestored {
		t.Fatalf("restore: %+v", restored)
	}
	wantFile(t, filepath.Join(work, name), "thrown away")
}

func sshPermissions(c *sshClient, far *machine) {
	t := c.t
	far.write("work/rights/f", nil)
	work := filepath.Join(far.root, "work", "rights")
	path := filepath.Join(work, "f")
	mode := func() os.FileMode {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info.Mode().Perm()
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
		c.job(api.MethodFilesPermissionsSet, api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: work},
			Paths: []string{"f"}, Files: &api.ModeChange{Set: 0o044}})
		if got := mode(); got != 0o644 {
			t.Errorf("mode %o, want 644", got)
		}
		return
	}
	// Windows has attributes and access lists instead of a mode.
	set := func(give, take []string) {
		var now api.FilesSecurity
		c.call(api.MethodFilesSecurityRead,
			api.FilesPermissionsRead{FilesAt: api.FilesAt{Root: work}, Paths: []string{"f"}}, &now)
		if len(now.Entries) != 1 || now.Entries[0].Reason != "" {
			t.Fatalf("security: %+v", now)
		}
		c.job(api.MethodFilesSecuritySet, api.FilesSecuritySet{FilesAt: api.FilesAt{Root: work},
			Entries: []api.SecurityEntry{{Path: "f", Revision: now.Entries[0].Revision}}, Set: give, Clear: take})
	}
	set([]string{api.AttributeReadOnly}, nil)
	if got := mode(); got&0o200 != 0 {
		t.Errorf("mode %o of a read-only file", got)
	}
	set(nil, []string{api.AttributeReadOnly})
	if got := mode(); got&0o200 == 0 {
		t.Errorf("mode %o, want it writable again", got)
	}
}

func sshArchives(c *sshClient, far *machine) {
	for _, format := range []string{api.ArchiveZip, api.ArchiveTarGz} {
		dir := "work/archive-" + format
		far.write(dir+"/tree/inner/a.txt", []byte("packed"))
		work := filepath.Join(far.root, filepath.FromSlash(dir))
		made := c.job(api.MethodFilesPack, api.FilesPack{FilesAt: api.FilesAt{Root: work},
			Names: []string{"tree"}, Name: "pack", Format: format})
		archive := filepath.Join(work, "pack."+format)
		if info, err := os.Stat(archive); err != nil || info.Size() == 0 {
			c.t.Fatalf("archive: %v (%+v)", err, made)
		}
		unpacked := c.job(api.MethodFilesUnpack, api.FilesAt{Root: work, Path: "pack." + format})
		out := filepath.Join(filepath.FromSlash(unpacked.Root), filepath.FromSlash(unpacked.Path))
		found := false
		for _, p := range []string{filepath.Join(out, "inner", "a.txt"), filepath.Join(out, "tree", "inner", "a.txt")} {
			b, err := os.ReadFile(p)
			found = found || err == nil && string(b) == "packed"
		}
		if !found || !strings.HasPrefix(out, work) {
			c.t.Errorf("unpacked %s does not hold the file: %+v", format, unpacked)
		}
	}
}

func sshUsage(c *sshClient, far *machine) {
	const size = 256 << 10
	far.write("work/usage/big/data", bytes.Repeat([]byte{'x'}, size))
	far.write("work/usage/small", []byte("x"))
	var started api.FileUsageStarted
	c.call(api.MethodFilesUsageStart, api.FilesAt{Root: filepath.Join(far.root, "work", "usage")}, &started)
	var usage api.FileUsage
	c.wait("the count", func() bool {
		c.call(api.MethodFilesUsageRead, api.FileUsageRead{FileUsageRef: api.FileUsageRef{Job: started.Job}}, &usage)
		return usage.Done
	})
	if usage.Failed || len(usage.Entries) != 2 || usage.Entries[0].Name != "big" || usage.Entries[0].Used < size {
		c.t.Errorf("usage: %+v", usage)
	}
	c.call(api.MethodFilesUsageEnd, api.FileUsageRef{Job: started.Job}, nil)
}

// sshCompare compares a folder here with one over there.
func sshCompare(c *sshClient, here, far *machine) {
	t := c.t
	for m, changed := range map[*machine]string{here: "left", far: "rite"} {
		m.write("tree/same", []byte("same"))
		m.write("tree/differs", []byte(changed))
	}
	here.write("tree/only-here", nil)
	far.write("tree/only-there", nil)
	// Else files of one size and time count as the same without a look at them.
	then := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(here.root, "tree", "differs"), then, then); err != nil {
		t.Fatal(err)
	}
	cmp := compare.Start(c.place(manager.Own, filepath.Join(here.root, "tree")),
		c.place(c.farID, filepath.Join(far.root, "tree")))
	defer cmp.Stop()
	limit := time.After(deadline)
	for !cmp.Status().State.Over() {
		select {
		case <-cmp.Wake():
		case <-limit:
			t.Fatalf("timed out: %+v", cmp.Status())
		}
	}
	if s := cmp.Status(); s.State != compare.Done {
		t.Fatalf("comparison: %+v", s)
	}
	for state, want := range map[treediff.State]string{treediff.Same: "same", treediff.Different: "differs",
		treediff.OnlyLeft: "only-here", treediff.OnlyRight: "only-there"} {
		if got, total := cmp.Entries(10, state); total != 1 || got[0].Path != want {
			t.Errorf("state %v: %+v, want %s", state, got, want)
		}
	}
}
