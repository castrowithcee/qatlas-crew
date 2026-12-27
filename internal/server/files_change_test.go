package server

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestFilesSaveByTwoClients(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a.txt"), "old\r\n")
	s := startServer(t, newFake())
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	one, two := s.connect(), s.connect()
	var read api.FileContent
	one.must(api.MethodFilesRead, api.FilesRead{FilesAt: at}, &read)
	write := api.FilesWrite{FilesAt: at, Text: "one\n", Revision: read.Revision, Encoding: read.Encoding, EOL: read.EOL}
	var first, second api.FileWritten
	one.must(api.MethodFilesWrite, write, &first)
	write.Text = "two\n"
	two.must(api.MethodFilesWrite, write, &second)
	if first.Status != api.FileSaved || second.Status != api.FileChanged || second.Revision != first.Revision {
		t.Errorf("%+v %+v", first, second)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "one\r\n" {
		t.Errorf("%q", b)
	}
	two.wantCode(api.CodeInvalid, api.MethodFilesCreate, api.FilesCreate{FilesAt: at})
	var renamed api.FileRenamed
	two.must(api.MethodFilesRename, api.FilesRename{FilesAt: at, Name: "b.txt"}, &renamed)
	var count api.FileCount
	two.must(api.MethodFilesCount, api.FilesAt{Root: filepath.Dir(dir), Path: filepath.Base(dir)}, &count)
	var kept, gone api.FileRemoved
	remove := api.FilesRemove{FilesAt: api.FilesAt{Root: filepath.Dir(dir), Path: filepath.Base(dir)}}
	two.must(api.MethodFilesRemove, remove, &kept)
	two.must(api.MethodFilesRemove, api.FilesRemove{FilesAt: api.FilesAt{Root: dir, Path: "b.txt"}}, &gone)
	if renamed.Path != "b.txt" || count.Files != 1 || kept.Status != api.FileNotEmpty || gone.Status != api.FileGone {
		t.Errorf("%+v %+v %+v %+v", renamed, count, kept, gone)
	}
}

func TestDraftOutlivesTheServer(t *testing.T) {
	state, dir := t.TempDir(), t.TempDir()
	put(t, filepath.Join(dir, "a.txt"), "old")
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	s := startSaved(t, newFake(), state, time.Hour)
	c := s.connect()
	var read api.FileContent
	c.must(api.MethodFilesRead, api.FilesRead{FilesAt: at}, &read)
	var stored api.DraftStored
	c.must(api.MethodDraftWrite, api.DraftWrite{
		FilesAt: at, Text: "unsaved", Revision: read.Revision, Encoding: read.Encoding,
	}, &stored)
	s.stop()

	s = startSaved(t, newFake(), state, time.Hour)
	c = s.connect()
	var kept api.Draft
	c.must(api.MethodDraftRead, at, &kept)
	if !stored.Available || !kept.Found || kept.Text != "unsaved" || kept.Revision != read.Revision || kept.Time == 0 {
		t.Fatalf("%+v %+v", stored, kept)
	}
	files, _ := os.ReadDir(filepath.Join(state, "drafts"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	if info, err := files[0].Info(); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Error(info.Mode(), err)
	}
	c.must(api.MethodFilesWrite, api.FilesWrite{
		FilesAt: at, Text: kept.Text, Revision: kept.Revision, Encoding: kept.Encoding,
	}, nil)
	var after api.Draft
	c.must(api.MethodDraftRead, at, &after)
	if after.Found || !after.Available {
		t.Errorf("%+v", after)
	}

	// A draft of an unknown format is neither replaced nor removed.
	file, _ := s.draftFile(dir, "a.txt")
	const newer = `{"format":99,"data":{}}`
	put(t, file, newer)
	c.wantCode(api.CodeInvalid, api.MethodDraftRead, at)
	c.wantCode(api.CodeInvalid, api.MethodDraftWrite, api.DraftWrite{FilesAt: at, Text: "x"})
	c.must(api.MethodDraftDrop, at, nil)
	if b, _ := os.ReadFile(file); string(b) != newer {
		t.Errorf("%q", b)
	}
}

func TestDraftWithoutState(t *testing.T) {
	c := startServer(t, newFake()).connect()
	at := api.FilesAt{Root: t.TempDir(), Path: "a"}
	var stored api.DraftStored
	var kept api.Draft
	c.must(api.MethodDraftWrite, api.DraftWrite{FilesAt: at, Text: "x"}, &stored)
	c.must(api.MethodDraftRead, at, &kept)
	if stored.Available || kept.Available || kept.Found {
		t.Errorf("%+v %+v", stored, kept)
	}
}

func TestFilesInTheExternalEditor(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(self, " ") {
		t.Skip("the test program has a space in its path")
	}
	dir, config := t.TempDir(), filepath.Join(t.TempDir(), "config.yaml")
	put(t, filepath.Join(dir, "-rf; x"), "")
	put(t, config, "format: 1\n")
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	fake := newFake()
	s := serveOn(t, fake, addr, l, nil, func(o *Options) { o.ConfigFile = config })
	c, _ := s.attach(80, 24)
	space := c.space(api.Launch{Dir: dir}).Space
	fake.next(t)
	edit := api.FilesEdit{FilesAt: api.FilesAt{Space: space, Path: "-rf; x"}, Focus: true}
	ask := func() (out api.FileEditing) {
		c.must(api.MethodFilesEdit, edit, &out)
		return out
	}
	if got := ask(); got.External || got.Pane != "" {
		t.Errorf("builtin: %+v", got)
	}
	put(t, config, "format: 1\nfile_editor: external\n")
	c.must(api.MethodConfigReload, nil, nil)

	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	if got := ask(); !got.External || got.Pane != "" || got.Reason == "" {
		t.Errorf("no editor: %+v", got)
	}
	t.Setenv("EDITOR", "qcrew-no-such-editor")
	if got := ask(); got.Pane != "" || got.Reason == "" {
		t.Errorf("missing editor: %+v", got)
	}
	t.Setenv("VISUAL", self+" --wait")
	got := ask()
	if got.Pane == "" || got.Reason != "" || got.Space != space {
		t.Fatalf("%+v", got)
	}
	command := fake.next(t).opts.Command
	if want := []string{self, "--wait", filepath.Join(dir, "-rf; x")}; !slices.Equal(command, want) {
		t.Errorf("command %q, want %q", command, want)
	}
}

// The editor has a tab in the stack it was called from, and gives way to the tab
// that was in sight there.
func TestFileEditorHasATabOfItsOwn(t *testing.T) {
	useEditor(t)
	dir, config := t.TempDir(), filepath.Join(t.TempDir(), "config.yaml")
	put(t, filepath.Join(dir, "a.txt"), "")
	put(t, config, "format: 1\nfile_editor: external\n")
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	fake := newFake()
	c, _ := serveOn(t, fake, addr, l, nil, func(o *Options) { o.ConfigFile = config }).attach(80, 24)
	home := c.space(api.Launch{Dir: dir})
	fake.next(t)
	c.must(api.MethodTabCreate, api.TabCreate{Space: home.Space}, nil) // next to the editor
	fake.next(t)
	var got api.FileEditing
	c.must(api.MethodFilesEdit, api.FilesEdit{FilesAt: api.FilesAt{Space: home.Space, Path: "a.txt"}, Focus: true}, &got)
	st := c.state()
	if tabs := st.Spaces[0].Tabs; len(tabs) != 3 || tabs[2].ID != got.Tab || tabs[2].Stack != tabs[0].Stack || st.View.Tab != got.Tab {
		t.Errorf("the editor is in %+v of %s", got, encode(tabs))
	}
	fake.next(t).exit(pty.Result{})
	testutil.WaitFor(t, deadline, "the editor to go", func() bool { return len(c.state().Panes) == 2 })
	at(t, c.state(), home.Pane)
}

func TestEditorKeepsOnlyTheUsersOptions(t *testing.T) {
	dir := t.TempDir()
	name := "vim"
	if runtime.GOOS == "windows" {
		name = "vim.exe"
	}
	vim := filepath.Join(dir, name)
	put(t, vim, "#!/bin/sh\n")
	if err := os.Chmod(vim, 0o755); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(vim, " ") {
		t.Skip("space in the path")
	}
	for set, want := range map[string][]string{vim: {vim}, vim + " -R": {vim, "-R"}} {
		got, reason := editorCommand(func(n string) string { return map[string]string{"EDITOR": set}[n] })
		if reason != "" || !slices.Equal(got, want) {
			t.Errorf("%q: %q %q", set, got, reason)
		}
	}
}
