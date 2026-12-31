package favorites

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/favorites"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

var machines = []Machine{{}, {ID: "b", Target: "build"}, {ID: "w", Target: "ssh://ann@webhost:2222"}}

// written is a file as another program keeps it.
const written = `# my places
version: 1
colors: {build: red}
favorites:
  # the logs
  - host: ann@buildhost
    path: /var/log
    kind: folder
    name: Logs
    tags: [ops, logs]
    pinned: true
  - host: nowhere
    path: ~/x
    kind: file
`

// ssh says that "build" and "ann@buildhost" are one machine.
func ssh(asked *[]string) Resolve {
	return func(_ context.Context, target, _ string) (remote.Endpoint, error) {
		if asked != nil {
			*asked = append(*asked, target)
		}
		switch target {
		case "build", "ann@buildhost":
			return remote.Endpoint{User: "ann", Host: "buildhost", Port: "22"}, nil
		case "nowhere":
			return remote.Endpoint{}, errors.New("no")
		}
		return remote.Endpoint{User: "ann", Host: target, Port: "22"}, nil
	}
}

func book(t *testing.T, content string, resolve Resolve) (*Book, func() string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "files", "favorites.yaml")
	if content != "" {
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return New(file, resolve), func() string {
		b, _ := os.ReadFile(file)
		return string(b)
	}
}

func TestAliasAndSpelledOutTargetAreOneMachine(t *testing.T) {
	var asked []string
	b, text := book(t, written, ssh(&asked))
	got, err := b.Read(context.Background(), machines)
	if err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	if !got[0].Known || got[0].Machine != "b" || got[1].Known {
		t.Errorf("matched %+v", got)
	}
	once := len(asked)
	if _, err := b.Read(context.Background(), machines); err != nil || len(asked) != once {
		t.Errorf("asked again: %q", asked)
	}
	// Adding under the other name changes nothing.
	if err := b.Add(context.Background(), machines, machines[1], "/home/ann", "/var/log", kit.Folder); err != nil {
		t.Fatal(err)
	}
	if text() != written {
		t.Errorf("changed:\n%s", text())
	}
}

func TestEqualNamesNeedNoSSH(t *testing.T) {
	var asked []string
	b, _ := book(t, "favorites:\n  - {host: build, path: /a}\n  - {path: /b}\n"+
		"  - {host: \"ssh://ann@webhost:2222\", path: /c}\n", ssh(&asked))
	got, err := b.Read(context.Background(), machines)
	if err != nil || len(asked) != 0 || got[0].Machine != "b" || got[1].Machine != "" || !got[1].Known || got[2].Machine != "w" {
		t.Error(got, asked, err)
	}
}

func TestAddAndRemoveKeepEverythingElse(t *testing.T) {
	b, text := book(t, written, ssh(nil))
	ctx := context.Background()
	if err := b.Add(ctx, machines, machines[0], "/home/me", "/home/me/notes", kit.Folder); err != nil {
		t.Fatal(err)
	}
	if err := b.Add(ctx, machines, machines[2], "/home/ann", "/srv", kit.SingleFile); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# my places", "# the logs", "colors:", "tags: [ops, logs]", "pinned: true", "name: Logs",
		"path: ~/notes", "host: ssh://ann@webhost:2222"} {
		if !strings.Contains(text(), want) {
			t.Errorf("no %q in\n%s", want, text())
		}
	}
	if err := b.Remove(ctx, machines, "", "/home/me", "/home/me/notes"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text(), "notes") || !strings.Contains(text(), "# the logs") {
		t.Error(text())
	}
	// The other name of the machine removes too.
	if err := b.Remove(ctx, machines, "b", "/home/ann", "/var/log"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text(), "Logs") || !strings.Contains(text(), "nowhere") {
		t.Error(text())
	}
}

func TestWritersAtTheSameTimeLoseNothing(t *testing.T) {
	b, _ := book(t, written, ssh(nil))
	other := New(b.file, ssh(nil)) // as another program
	var wait sync.WaitGroup
	for i := range 20 {
		wait.Go(func() {
			by := []*Book{b, other}[i%2]
			if err := by.Add(context.Background(), machines, machines[0], "/h", fmt.Sprintf("/d/%d", i), kit.Folder); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	got, err := b.Read(context.Background(), machines)
	if err != nil || len(got) != 22 {
		t.Error(len(got), err)
	}
}

func TestDamagedFileStaysAndMissingOneIsEmpty(t *testing.T) {
	const broken = "favorites:\n  - path: [\n"
	b, text := book(t, broken, nil)
	ctx := context.Background()
	if _, err := b.Read(ctx, machines); err == nil {
		t.Error("read")
	}
	if err := b.Add(ctx, machines, machines[0], "/h", "/h/a", kit.Folder); err == nil || text() != broken {
		t.Error(err, text())
	}
	if err := b.Remove(ctx, machines, "", "/h", "/h/a"); err == nil || text() != broken {
		t.Error(err, text())
	}

	b, text = book(t, "", nil)
	if got, err := b.Read(ctx, machines); err != nil || len(got) != 0 || b.Stamp() != "none" {
		t.Error(got, err)
	}
	if err := b.Add(ctx, machines, machines[0], "/h", "/h/a", kit.Folder); err != nil || !strings.Contains(text(), "path: ~/a") {
		t.Error(err, text())
	}
}

func TestPathsAndHosts(t *testing.T) {
	for native, slashed := range map[string]string{`C:\a\b`: "/C:/a/b", `C:\`: "/C:/", "/a": "/a"} {
		if got := Slashed(native); got != slashed || Native(got) != native {
			t.Error(native, got, Native(got))
		}
	}
	for target, want := range map[string]string{"ssh://web": "web", "ssh://a@web": "a@web", "ssh://a@web:22": "ssh://a@web:22",
		"a@web": "a@web", "": ""} {
		if got := hostName(target); got != want {
			t.Error(target, got)
		}
	}
}
