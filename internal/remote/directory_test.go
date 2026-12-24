package remote

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func TestDirectory(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	first, err := Add(l, " Build ", "ssh://dev@example.com:2222", "")
	if err != nil || first.Name != "Build" || first.Session != "default" || !first.Enabled || len(first.ID) != 32 {
		t.Fatal(first, err)
	}
	second, err := Add(l, "Other", "ssh://dev@example.com:2222", "")
	if err != nil || second.ID == first.ID {
		t.Fatal(second, err)
	}
	checkChanges(t, l, first, second)
}

func checkChanges(t *testing.T, l store.Layout, first, second Machine) {
	t.Helper()
	if _, err := Add(l, "Build", "example.org", ""); err == nil {
		t.Error("a name was taken twice")
	}
	if _, err := Rename(l, "Other", "Build"); err == nil {
		t.Error("renamed to a taken name")
	}
	if m, err := Rename(l, first.ID, "New"); err != nil || m.ID != first.ID || m.Target != first.Target {
		t.Fatal(m, err)
	}
	if _, err := SetEnabled(l, "New", false); err != nil {
		t.Fatal(err)
	}
	if m, err := Find(l, "New"); err != nil || m.Enabled {
		t.Fatal(m, err)
	}
	if _, err := Remove(l, "New"); err != nil {
		t.Fatal(err)
	}
	if _, err := Remove(l, "New"); !errors.Is(err, ErrUnknownMachine) {
		t.Fatal(err)
	}
	if all, err := Machines(l); err != nil || len(all) != 1 || all[0] != second {
		t.Fatal(all, err)
	}
}

func TestDirectoryRefuses(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	for _, target := range []string{
		"", " ", "-oProxyCommand=x", "host\nname", "ssh://dev:secret@example.com", "dev:secret@example.com",
		strings.Repeat("h", maxTarget+1),
	} {
		if _, err := Add(l, "m", target, ""); err == nil {
			t.Errorf("target %q was taken", target)
		}
	}
	if err := CheckTarget("ssh://dev@[::1]:2222"); err != nil {
		t.Error(err)
	}
	for _, name := range []string{"", "a\x1b", strings.Repeat("n", maxName+1)} {
		if _, err := Add(l, name, "example.com", ""); err == nil {
			t.Errorf("name %q was taken", name)
		}
	}
	if _, err := Add(l, "m", "example.com", "a b"); err == nil {
		t.Error("a bad session name was taken")
	}
}

func TestDirectoryKeepsForeignFiles(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	if err := l.Ensure(); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{
		`{"format":2,"data":{}}`,
		`{"format":1,"data":{"machines":[{"id":"00000000000000000000000000000000","name":"m","target":"-x","session":"default"}]}}`,
	} {
		if err := os.WriteFile(directoryFile(l), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Add(l, "m2", "example.com", ""); err == nil {
			t.Error("added to", content)
		}
		if now, err := os.ReadFile(directoryFile(l)); err != nil || string(now) != content {
			t.Error("the file was changed:", string(now), err)
		}
	}
}

func TestDirectoryConcurrentAdds(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	add := func(i int) {
		if _, err := Add(l, fmt.Sprintf("m%d", i), "example.com", ""); err != nil {
			t.Error(err)
		}
	}
	// So few that they fit into the time one waits for the others, even on a slow disk.
	const atOnce = 16
	var wg sync.WaitGroup
	for i := range atOnce {
		wg.Add(1)
		go func() {
			defer wg.Done()
			add(i)
		}()
	}
	wg.Wait()
	for i := atOnce; i < MaxMachines; i++ {
		add(i)
	}
	all, err := Machines(l)
	if err != nil || len(all) != MaxMachines {
		t.Fatal(len(all), err)
	}
	if _, err := Add(l, "one more", "example.com", ""); err == nil {
		t.Error("more than the limit was saved")
	}
}

func TestWatch(t *testing.T) {
	l := store.Layout{Root: filepath.Join(t.TempDir(), "crew")}
	w := Watch{Layout: l}
	look := func(want string) {
		t.Helper()
		all, changed, err := w.Machines()
		got := "same"
		switch {
		case err != nil:
			got = "error"
		case changed:
			got = "changed:"
			for _, m := range all {
				got += " " + m.Name
			}
		}
		if got != want {
			t.Fatalf("got %q, want %q (%v)", got, want, err)
		}
	}
	look("same")
	if _, err := os.Stat(l.Root); !errors.Is(err, os.ErrNotExist) {
		t.Error("looking created the home")
	}
	if _, err := Add(l, "one", "example.com", ""); err != nil {
		t.Fatal(err)
	}
	look("changed: one")
	look("same")
	if _, err := Rename(l, "one", "another"); err != nil {
		t.Fatal(err)
	}
	look("changed: another")
	good, err := os.ReadFile(directoryFile(l))
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ content, want string }{{"{", "error"}, {string(good), "changed: another"}} {
		if err := os.WriteFile(directoryFile(l), []byte(step.content), 0o600); err != nil {
			t.Fatal(err)
		}
		if step.want == "error" {
			look("error")
		}
		look(step.want)
	}
	look("same")
	if err := os.Remove(directoryFile(l)); err != nil {
		t.Fatal(err)
	}
	look("changed:")
	look("same")
}
