package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// discardSpace is changeSpace with a trash of its own and a connection that has caps.
func discardSpace(t *testing.T, caps ...string) (c *testClient, at api.GitAt, repo, state, bin string) {
	t.Helper()
	ownTrash(t) // for its skip, the home is the one of changeServer
	s, _, at, repo, state := changeServer(t)
	bin = trashOf(os.Getenv("HOME"))
	return s.connect(caps...), at, repo, state, bin
}

func discardNow(t *testing.T, c *testClient, at api.GitAt, path string) (out api.GitDiscarded) {
	t.Helper()
	c.must(api.MethodGitDiscard, api.GitDiscard{GitAt: at, Path: path, Revision: changeOf(t, c, at, path).Revision, Confirm: true}, &out)
	return out
}

func TestGitDiscardNeedsConfirm(t *testing.T) {
	c, at, repo, _ := changeSpace(t)
	put(t, filepath.Join(repo, "kept"), "lost\n")
	ch := changeOf(t, c, at, "kept")
	c.wantCode(api.CodeInvalid, api.MethodGitDiscard, api.GitDiscard{GitAt: at, Path: "kept", Revision: ch.Revision})
	wantText(t, repo, "kept", "lost\n")
}

func TestGitDiscardGoesToTheTrash(t *testing.T) {
	c, at, repo, state, _ := discardSpace(t, proto.CapFilesUndo, proto.CapFilesTrash)
	before, err := os.ReadFile(filepath.Join(repo, "kept"))
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(repo, "kept"), "changed\n")
	put(t, filepath.Join(repo, "new"), "new\n")
	kept, added := discardNow(t, c, at, "kept"), discardNow(t, c, at, "new")
	if out := gitOut(t, repo, "status", "--porcelain"); out != "" {
		t.Errorf("status: %q", out)
	}
	if got := trashFrom(c, repo); len(got) != 2 {
		t.Errorf("in the trash: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(state, discardedFolder)); !os.IsNotExist(err) {
		t.Errorf("a copy in the state folder: %v", err)
	}
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: added.Undo}), api.EntryUndone{Path: "new", Status: api.FileUndone, To: "new"})
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: kept.Undo}), api.EntryUndone{Path: "kept", Status: api.FileUndone, To: "kept"})
	wantText(t, repo, "new", "new\n")
	wantText(t, repo, "kept", "changed\n")
	if got := trashFrom(c, repo); len(got) != 0 {
		t.Errorf("left in the trash: %+v", got)
	}

	// A deleted file comes back and leaves nothing for the trash.
	if err := os.Remove(filepath.Join(repo, "kept")); err != nil {
		t.Fatal(err)
	}
	if got := discardNow(t, c, at, "kept"); got.Undo != "" {
		t.Errorf("%+v", got)
	}
	wantText(t, repo, "kept", string(before))
}

func TestGitDiscardOverwritesNothingNewer(t *testing.T) {
	c, at, repo, _, _ := discardSpace(t, proto.CapFilesUndo, proto.CapFilesTrash)
	put(t, filepath.Join(repo, "kept"), "changed\n")
	got := discardNow(t, c, at, "kept")
	put(t, filepath.Join(repo, "kept"), "newer\n")
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: got.Undo}),
		api.EntryUndone{Path: "kept", Status: api.FileKept, Reason: "it has changed since"})
	wantText(t, repo, "kept", "newer\n")
	all := trashFrom(c, repo)
	if len(all) != 1 {
		t.Fatalf("%+v", all)
	}
	var back api.TrashOutcome
	c.must(api.MethodTrashRestore, all[0], &back)
	if back.Status != api.FileRestored || filepath.Base(back.Beside) != "kept 2" {
		t.Errorf("%+v", back)
	}
	wantText(t, repo, "kept", "newer\n")
	wantText(t, repo, "kept 2", "changed\n")
}

func TestGitDiscardUndoKeepsWhatIsStagedNoMore(t *testing.T) {
	c, at, repo, _, _ := discardSpace(t, proto.CapFilesUndo, proto.CapFilesTrash)
	put(t, filepath.Join(repo, "kept"), "staged\n")
	gitAt(t, repo, "add", "kept")
	put(t, filepath.Join(repo, "kept"), "changed\n")
	got := discardNow(t, c, at, "kept")
	gitAt(t, repo, "reset", "-q")
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: got.Undo}),
		api.EntryUndone{Path: "kept", Status: api.FileKept, Reason: "it has changed since"})
	wantText(t, repo, "kept", "staged\n")
	gitAt(t, repo, "add", "kept")
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: got.Undo}), api.EntryUndone{Path: "kept", Status: api.FileUndone, To: "kept"})
	wantText(t, repo, "kept", "changed\n")
}

func TestGitDiscardWithoutATrash(t *testing.T) {
	c, at, repo, _, bin := discardSpace(t, proto.CapFilesUndo, proto.CapFilesTrash)
	put(t, bin, "no folder")
	for _, path := range []string{"kept", "new"} {
		put(t, filepath.Join(repo, path), "mine\n")
		c.wantCode(api.CodeInvalid, api.MethodGitDiscard,
			api.GitDiscard{GitAt: at, Path: path, Revision: changeOf(t, c, at, path).Revision, Confirm: true})
		wantText(t, repo, path, "mine\n")
	}
}
