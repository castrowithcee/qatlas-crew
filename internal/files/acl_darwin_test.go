package files

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func chmod(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("/bin/chmod", args...).CombinedOutput(); err != nil {
		t.Fatalf("chmod %q: %v: %s", args, err, out)
	}
}

// acl returns the access list of a file as ls shows it, one entry per line.
func acl(t *testing.T, file string) string {
	t.Helper()
	out, err := exec.Command("/bin/ls", "-lde", file).CombinedOutput()
	if err != nil {
		t.Fatalf("ls: %v: %s", err, out)
	}
	_, list, _ := strings.Cut(string(out), "\n")
	return list
}

// checkNewFile checks that the new file has the access list before the content is written, and reports that it did.
func checkNewFile(t *testing.T, dir, list string) *bool {
	checked := false
	setFault(t, func(step string) error {
		if step != "write" {
			return nil
		}
		checked = true
		made, err := filepath.Glob(filepath.Join(dir, ".qcrew-save-*"))
		if err != nil || len(made) != 1 {
			t.Errorf("new files %q, %v", made, err)
		} else if got := acl(t, made[0]); got != list {
			t.Errorf("before the content is written: %q, want %q", got, list)
		}
		return nil
	})
	return &checked
}

func TestSaveKeepsAccessList(t *testing.T) {
	const inherited = "everyone allow read,file_inherit"
	for name, c := range map[string]struct {
		prepare func(t *testing.T, dir, file string)
		want    string // part of the list, empty for a file without one
	}{
		"own": {func(t *testing.T, _, file string) {
			chmod(t, "+a", "everyone deny execute", file)
			chmod(t, "+a", "nobody deny read", file)
		}, "nobody deny read"},
		"own in a folder that hands one down": {func(t *testing.T, dir, file string) {
			chmod(t, "+a", "nobody deny read", file)
			chmod(t, "+a", inherited, dir)
		}, "nobody deny read"},
		"inherited from a folder that has none now": {func(t *testing.T, dir, file string) {
			chmod(t, "+a", inherited, dir)
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			put(t, dir, "a.txt", "old\n")
			chmod(t, "-N", dir)
		}, "inherited allow read"},
		"none in a folder that hands one down": {func(t *testing.T, dir, _ string) {
			chmod(t, "+a", inherited, dir)
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			tr, dir := tree(t)
			put(t, dir, "a.txt", "old\n")
			file := filepath.Join(dir, "a.txt")
			c.prepare(t, dir, file)
			before := acl(t, file)
			if !strings.Contains(before, c.want) || (before == "") != (c.want == "") {
				t.Fatalf("prepared %q, want %q", before, c.want)
			}
			checked := checkNewFile(t, dir, before)
			e := editOf(t, tr, "a.txt")
			e.Text = "new\n"
			if _, err := tr.Save("a.txt", e); err != nil {
				t.Fatal(err)
			}
			if got := acl(t, file); got != before || !*checked {
				t.Errorf("after saving: %q, want %q, checked %v", got, before, *checked)
			}
			if got := get(t, dir, "a.txt"); got != "new\n" {
				t.Errorf("content %q", got)
			}
		})
	}
}

func TestSaveRefusesAccessListThatForbidsToReplace(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "a.txt", "old\n")
	file := filepath.Join(dir, "a.txt")
	chmod(t, "+a", "everyone deny delete", file)
	t.Cleanup(func() { chmod(t, "-N", file) })
	before := acl(t, file)
	e := editOf(t, tr, "a.txt")
	e.Text = "new\n"
	if _, err := tr.Save("a.txt", e); !errors.Is(err, ErrRights) {
		t.Errorf("got %v, want %v", err, ErrRights)
	}
	if got := get(t, dir, "a.txt"); got != "old\n" || acl(t, file) != before {
		t.Errorf("content %q, access list %q", got, acl(t, file))
	}
	if got := names(t, dir); len(got) != 1 {
		t.Errorf("left behind: %q", got)
	}
}

func TestAccessListThatCannotBeKept(t *testing.T) {
	_, dir := tree(t)
	put(t, dir, "a.txt", "old\n")
	file := filepath.Join(dir, "a.txt")
	chmod(t, "+a", "nobody deny read", file)
	from, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = from.Close() }()
	r, w, err := os.Pipe() // a pipe takes no access list
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = r.Close(), w.Close() }()
	if err := keepAttributes(w, from); !errors.Is(err, ErrRights) {
		t.Errorf("got %v, want %v", err, ErrRights)
	}
}

func TestElevatedRefusesAccessLists(t *testing.T) {
	e, _ := service(t)
	dir := served(t)
	file, sub := filepath.Join(dir, "sub", "a.txt"), filepath.Join(dir, "sub")
	save := func(text string) error {
		t.Helper()
		c, err := e.Read(dir, "link")
		if err != nil {
			t.Fatal(err)
		}
		_, err = e.Save(dir, "link", Edit{Text: text, Encoding: c.Encoding, EOL: c.EOL, Revision: c.Revision})
		return err
	}
	chmod(t, "+a", "nobody deny read", file)
	if err := save("one"); !errors.Is(err, ErrRights) {
		t.Errorf("list of the file: %v", err)
	}
	chmod(t, "-N", file)
	chmod(t, "+a", "nobody deny read,file_inherit", sub)
	if err := save("two"); !errors.Is(err, ErrRights) {
		t.Errorf("list for new files: %v", err)
	}
	chmod(t, "-N", sub)
	chmod(t, "+a", "nobody deny delete", sub)
	if err := save("three"); err != nil {
		t.Errorf("list of the folder alone: %v", err)
	}
	chmod(t, "-N", sub)
}
