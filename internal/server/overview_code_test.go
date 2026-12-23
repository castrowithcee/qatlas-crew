package server

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestOverviewCountsCode(t *testing.T) {
	c, at, dir := gitSpace(t)
	repo := filepath.Join(dir, "a")
	put(t, filepath.Join(repo, "x.go"), "package a\n// c\n")
	commitAll(t, repo, "code")
	var got api.OverviewCode
	c.must(api.MethodOverviewCode, at, &got)
	if got.Commit == "" || got.Lines != 1 || got.Incomplete ||
		len(got.Languages) != 1 || got.Languages[0] != (api.OverviewLanguage{Name: "Go", Lines: 1}) {
		t.Errorf("code: %+v", got)
	}
	c.wantCode(api.CodeNotFound, api.MethodOverviewCode, api.GitAt{Space: at.Space, Repo: ".."})
}

// Two servers of one user share the cache: between all their clients one repository is counted at a time.
func TestOnlyOneRepositoryIsCounted(t *testing.T) {
	cache := t.TempDir()
	dir := t.TempDir()
	gitAt(t, dir, "init", "-q", "-b", "main")
	put(t, filepath.Join(dir, "x.go"), "package a\n")
	commitAll(t, dir, "code")
	s := startServerWithOptions(t, func(o *Options) { o.CacheDir = cache })
	c, _ := s.attach(80, 24)
	at := api.GitAt{Space: c.space(api.Launch{Dir: dir}).Space}

	release, err := New(Options{CacheDir: cache}).countTurn(context.Background()) // another server counts
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.countTurn(ctx); err == nil {
		t.Error("a second turn was given")
	}
	var got api.OverviewCode
	answer := make(chan error, 1)
	go func() { answer <- c.call(api.MethodOverviewCode, at, &got) }()
	var st api.State
	c.must(api.MethodStateGet, nil, &st) // other requests go on
	select {
	case <-answer:
		t.Error("counted while another repository was")
	default:
	}
	release()
	if err := <-answer; err != nil || got.Lines != 1 {
		t.Errorf("%+v %v", got, err)
	}
}
