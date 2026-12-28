package ui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

func TestProvidedIsKnownByNameAndAddress(t *testing.T) {
	const host = "github.com"
	for address, want := range map[string]bool{
		"https://github.com/castrowithcee/qatlas-snippets":           true,
		"https://GitHub.com/castrowithcee/Qatlas-Snippets.git/":      true,
		"https://someone@" + host + "/castrowithcee/qatlas-snippets": true,
		"git@" + host + ":castrowithcee/qatlas-snippets.git":         true,
		"ssh://git@" + host + ":22/castrowithcee/qatlas-snippets":    true,
		"https://github.com/example/qatlas-snippets":                 false,
		"https://git.example.com/castrowithcee/qatlas-snippets":      false,
		"https://github.com/castrowithcee/qatlas-snippets-of-a-team": false,
		"": false,
	} {
		if got := provided(snippetsync.Entry{Name: "team", Address: address}); got != want {
			t.Errorf("%q: %v", address, got)
		}
	}
	if !provided(snippetsync.Entry{Name: "Qatlas", Address: "/srv/mirror"}) {
		t.Error("the name does not count")
	}
}

// provide makes a repository on this device the one that is provided.
func provide(t *testing.T, address string) {
	t.Helper()
	old := providedSources
	t.Cleanup(func() { providedSources = old })
	providedSources = []snippetsource.Provided{{Name: "qatlas", Address: address}}
}

func TestProvidedSourceIsNeverATarget(t *testing.T) {
	f, path, _ := snipping(t, wide, 40, ownSnippets)
	for _, name := range []string{"qatlas", "alias", "team"} {
		addSource(t, path, name, map[string]string{"snippets/" + name + "-one.yaml": "name: from " + name + "\ntext: uptime\n"})
		mayWrite(t, path, name)
	}
	listed, err := sourceFolder(t, path).Load()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(listed, func(e snippetsync.Entry) bool { return e.Name == "alias" })
	provide(t, listed[i].Address)
	b := f.model.readSnippets(f.client.Focused())
	if got := b.targets(); !slices.Equal(got, []string{ownSource, "team"}) {
		t.Fatalf("targets %q", got)
	}

	for _, name := range []string{"qatlas", "alias"} {
		e, ok := b.find(snippetID + name + "/" + name + "-one")
		if !ok {
			t.Fatalf("no snippet of %s", name)
		}
		if b.canWrite(e.source) {
			t.Errorf("a snippet of %s can be changed and deleted", name)
		}
		f.model.editSnippet(b, &e)
		f.says("your own version")
		f.formTo(partText)
		f.put(" -p")
		f.press("ctrl+s")
		own := loaded(t, path)
		i := slices.IndexFunc(own, func(s snippets.Stored) bool { return s.Name == e.Name })
		if i < 0 || own[i].Command != "uptime -p" || own[i].Replaces != name+"/"+e.ID {
			t.Errorf("own snippets %+v", own)
		}
	}
}

// tip is the last commit of a repository.
func tip(t *testing.T, bare string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", bare, "rev-parse", "main").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return string(out)
}

func TestNothingIsSentToAProvidedSource(t *testing.T) {
	bare := remoteRepo(t)
	_, otherDir := syncDevice(t, bare)
	ownSnippet(t, otherDir, "useful")
	other := sourceFolder(t, otherDir)
	if err := other.Sync(context.Background(), ownSource); err != nil {
		t.Fatal(err)
	}

	f, dir := sourcesDevice(t, wide, 40)
	gone := bare + ".gone"
	if err := os.Rename(bare, gone); err != nil {
		t.Fatal(err)
	}
	provide(t, bare)
	manager, err := f.model.snippetManager()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = manager.SetEnabled(context.Background(), "qatlas", true)
	if err := os.Rename(gone, bare); err != nil {
		t.Fatal(err)
	}
	if err := manager.Sync(context.Background(), "qatlas"); err != nil {
		t.Fatalf("a first try without the server holds up the next: %v", err)
	}

	before := tip(t, bare)
	file := filepath.Join(dir, "qatlas", "snippets", "mine.yaml")
	writeSnippets(t, file, "name: mine\ntext: uptime\n")
	var problem *snippetsource.Problem
	if err := manager.Sync(context.Background(), "qatlas"); !errors.As(err, &problem) || problem.Kind != snippetsource.ProblemUnsent {
		t.Errorf("the change is not told: %v", err)
	}
	if tip(t, bare) != before {
		t.Error("the change was sent")
	}
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the change is lost: %v", err)
	}
	f.model.side.SnippetSync = true
	f.startSync()
	if got := f.model.syncText(); !strings.Contains(got, "Your changes there are never sent.") {
		t.Errorf("the status says %q", got)
	}
	f.openSources()
	f.wantScreen("stay on this device, as nothing is")

	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := manager.Sync(context.Background(), "qatlas"); err != nil {
		t.Errorf("still held after the change is undone: %v", err)
	}
}

// What the check before a transfer cannot see: a history that was written anew, and what changes meanwhile.
func TestGitRefusesToPushToAProvidedSource(t *testing.T) {
	bare := remoteRepo(t)
	_, otherDir := syncDevice(t, bare)
	ownSnippet(t, otherDir, "useful")
	if err := sourceFolder(t, otherDir).Sync(context.Background(), ownSource); err != nil {
		t.Fatal(err)
	}
	f, dir := sourcesDevice(t, wide, 40)
	provide(t, bare)
	manager, err := f.model.snippetManager()
	if err != nil {
		t.Fatal(err)
	}
	if a, err := manager.SetEnabled(context.Background(), "qatlas", true); err != nil {
		t.Fatalf("%+v: %v", a, err)
	}
	if out, err := exec.Command("git", "-C", bare, "update-ref", "-d", "refs/heads/main").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	_ = manager.Sync(context.Background(), "qatlas")
	writeSnippets(t, filepath.Join(dir, "qatlas", "snippets", "mine.yaml"), "name: mine\ntext: uptime\n")
	_ = sourceFolder(t, dir).Sync(context.Background(), "qatlas") // as if it was written after the check
	if out, err := exec.Command("git", "-C", bare, "rev-parse", "--verify", "main").CombinedOutput(); err == nil {
		t.Errorf("something was sent: %s", out)
	}
}

func TestTheOwnCollectionIsNotSentToAProvidedAddress(t *testing.T) {
	bare := remoteRepo(t)
	f, dir := sourcesDevice(t, wide, 40)
	provide(t, bare)
	ownSnippet(t, dir, "private")
	manager, err := f.model.snippetManager()
	if err != nil {
		t.Fatal(err)
	}
	if a := manager.Connect(context.Background(), bare); a.Outcome == snippetsource.Connected {
		t.Error("connected")
	}
	if out, err := exec.Command("git", "-C", bare, "rev-parse", "--verify", "main").CombinedOutput(); err == nil {
		t.Errorf("the collection was sent: %s", out)
	}
}
