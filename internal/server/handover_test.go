package server

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// A client that is told of the handover can still keep a draft, which the next
// server has. One without the capability only loses its connection.
func TestClientsAreToldOfAHandover(t *testing.T) {
	h := startHolder(t, newFake(), 0)
	s := h.server()
	told := s.connect(proto.CapHandover)
	told.must(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, nil)
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a.txt"), "old\n")
	made := told.space(api.Launch{Dir: dir})
	older, _ := s.attach(80, 24)
	late := s.connect(proto.CapHandover)

	s.connect().must(api.MethodServerHandover, api.Handover{KeepAll: true}, nil)
	told.waitEvent(api.EventHandover, func(api.Event) bool { return true })
	late.must(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, nil)
	late.waitEvent(api.EventHandover, func(api.Event) bool { return true })
	if rw, err := proto.Dial(s.addr); err == nil {
		if _, err := proto.ClientHandshake(rw, proto.Hello{Version: 1, MinVersion: 1, Program: "test"}); err == nil {
			t.Error("a new connection is taken")
		}
		rw.Close()
	}
	at := api.FilesAt{Space: made.Space, Path: "a.txt"}
	var kept api.DraftStored
	told.must(api.MethodDraftWrite, api.DraftWrite{FilesAt: at, Text: "new\n", Revision: "r", Encoding: "utf-8"}, &kept)
	told.conn.Close()
	late.conn.Close()
	wait(t, "the end of the older client", older.ended)
	wait(t, "Serve to return", s.ended)
	if older.eventCount(api.EventHandover) != 0 {
		t.Error("a client without the capability was told")
	}

	c, _ := h.server().attach(80, 24)
	var draft api.Draft
	c.must(api.MethodDraftRead, at, &draft)
	if !kept.Available || !draft.Found || draft.Text != "new\n" {
		t.Errorf("kept %+v, the draft is %+v", kept, draft)
	}
}

// A client that does not go holds up the handover only for a moment.
func TestHandoverDoesNotWaitForever(t *testing.T) {
	s := startHolder(t, newFake(), 0).server()
	stays := s.connect(proto.CapHandover)
	stays.must(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, nil)
	s.connect().must(api.MethodServerHandover, nil, nil)
	wait(t, "Serve to return", s.ended)
}

func TestHandoverWaitsForGit(t *testing.T) {
	s := startHolder(t, newFake(), 0).server()
	repo := t.TempDir()
	unlock, err := s.lockRepo(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if s.finishGit(50 * time.Millisecond) {
		t.Fatal("the running action is ignored")
	}
	asked := make(chan error, 1)
	c := s.connect()
	go func() { asked <- c.call(api.MethodServerHandover, nil, nil) }()
	select {
	case err := <-asked:
		t.Fatalf("answered while git runs: %v", err)
	case <-time.After(5 * handoverPoll):
	}
	s.connect().must(api.MethodStateGet, nil, nil) // meanwhile it goes on
	unlock()
	if err := <-asked; err != nil {
		t.Fatal(err)
	}
	if _, err := s.lockRepo(context.Background(), repo); err == nil {
		t.Error("another action starts")
	}
	wait(t, "Serve to return", s.ended)
}

func TestHandoverSparesCommands(t *testing.T) {
	for _, kind := range []string{api.CommandInPopup, api.CommandBackground} {
		t.Run(kind, func(t *testing.T) {
			fake := newFake()
			s := startHolder(t, fake, 0).server(func(o *Options) { o.Starter = fake })
			c, _ := s.attach(80, 24)
			made := c.space(api.Launch{})
			fake.next(t)
			c.waitStarted(made.Pane)
			run(c, made.Pane, kind)
			term := fake.next(t)
			other := s.connect()
			other.wantCode(api.CodeBusy, api.MethodServerHandover, api.Handover{KeepAll: true})
			term.exit(pty.Result{ExitCode: 1})
			c.waitEvent(api.EventCommandEnded, func(api.Event) bool { return true })
			waitKilled(t, term)
			testutil.WaitFor(t, deadline, "the end of the command", func() bool { return !s.runsCommands() })
			other.must(api.MethodServerHandover, api.Handover{KeepAll: true}, nil)
			wait(t, "Serve to return", s.ended)
		})
	}
}
