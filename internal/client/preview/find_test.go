package preview

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

func TestFolderThatIsServed(t *testing.T) {
	r := newRig(t, map[string]string{
		"repo/.git/HEAD": "ref", "repo/a/b/page.html": "x", "repo/top.html": "x",
		"repo/sub/.git": "gitdir: ../.git/worktrees/sub", "repo/sub/c/page.html": "x",
		"repo/.drafts/new/page.html": "x", "plain/a/page.html": "x", "outside/page.html": "x",
		"repo/empty/.git/": "", "repo/empty/page.html": "x",
	})
	cases := map[string]string{
		"repo/a/b/page.html": "repo", "repo/top.html": "repo",
		"repo/sub/c/page.html":       "repo/sub",         // a worktree or submodule, whose .git is a file
		"repo/.drafts/new/page.html": "repo/.drafts/new", // the server hides it in the project
		"repo/empty/page.html":       "repo",             // git does not take an empty .git either
		"plain/a/page.html":          "plain/a",
	}
	if os.Symlink(filepath.Join(r.dir, "outside"), filepath.Join(r.dir, "repo", "link")) == nil {
		cases["repo/link/page.html"] = "repo/link" // it leaves the project
	}
	for name, want := range cases {
		page := r.shows(r.order(name))
		if got := page.of.folder; got != filepath.Join(r.dir, filepath.FromSlash(want)) {
			t.Errorf("%s is served from %s, want %s", name, got, want)
		}
	}
}

func TestFolderAloneInAProject(t *testing.T) {
	r := newRig(t, map[string]string{"repo/.git/HEAD": "ref", "repo/a/page.html": "x"})
	o := r.order("repo/a/page.html")
	o.Alone = true
	if got := r.shows(o).of.folder; got != filepath.Join(r.dir, "repo", "a") {
		t.Errorf("served from %s", got)
	}
}

// asked is a machine without any .git, which keeps what it is asked for.
type asked struct {
	transfer.Side
	all []string
}

func (a *asked) Check(_ context.Context, p api.TransferCheck) (api.TransferNames, error) {
	a.all = append(a.all, p.Root+"|"+p.Names[0])
	if len(a.all) == 2 {
		return api.TransferNames{}, errors.New("not for you")
	}
	return api.TransferNames{Names: []api.TransferName{{}}}, nil
}

func TestProjectIsLookedForInSingleFolders(t *testing.T) {
	for folder, want := range map[string][]string{
		"/a/b/c":               {"/a/b/c|.git", "/a/b|.git", "/a|.git", "/|.git"},
		"/":                    {"/|.git"},
		"/a/.b/c":              {"/a/.b/c|.git", "/a/.b|.git"},
		`C:\a\b`:               {`C:\a\b|.git`, `C:\a|.git`, `C:\|.git`},
		`\\host\share\a`:       {`\\host\share\a|.git`, `\\host\share|.git`},
		"/deep/ünï cöde/x y/z": {"/deep/ünï cöde/x y/z|.git", "/deep/ünï cöde/x y|.git", "/deep/ünï cöde|.git", "/deep|.git", "/|.git"},
	} {
		s := &asked{}
		got, err := around(context.Background(), s, Order{Folder: folder, File: "x.html"})
		if err != nil || got.path != "" {
			t.Errorf("%s: found %+v, %v", folder, got, err)
		}
		if len(s.all) != len(want) {
			t.Errorf("%s: asked %q, want %q", folder, s.all, want)
			continue
		}
		for i := range want {
			if s.all[i] != want[i] {
				t.Errorf("%s: asked %q, want %q", folder, s.all, want)
			}
		}
	}
}

// An open page asks once a second, which must not become a login a second at a machine that refuses it.
func TestAMachineIsLeftAloneAfterAFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dials := 0
		l := &line{dial: func(context.Context) (transfer.Side, error) {
			dials++
			return nil, errors.New("no route")
		}}
		for range 25 {
			if _, err := l.open(context.Background()); err == nil {
				t.Fatal("connected")
			}
			time.Sleep(time.Second)
		}
		if dials != 3 {
			t.Errorf("%d attempts in 25 seconds", dials)
		}
	})
}
