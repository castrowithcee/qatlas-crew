package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestSudo(t *testing.T) {
	s, c := attach(t, oneSpace)
	var got []api.SudoState
	done := func(st api.SudoState, err error) {
		if err != nil {
			t.Error(err)
		}
		got = append(got, st)
	}
	s.Answer(api.MethodSudoStart, func(json.RawMessage) (any, string) {
		return api.SudoState{Status: api.SudoAsksPassword}, ""
	})
	s.Answer(api.MethodSudoAnswer, func(raw json.RawMessage) (any, string) {
		var a api.SudoAnswer
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Error(err)
		}
		return api.SudoState{Status: api.SudoOpen, Again: string(a.Password) != "invented-ü\"right"}, ""
	})
	s.Answer(api.MethodSudoState, func(json.RawMessage) (any, string) { return api.SudoState{Status: api.SudoClosed}, "" })
	password := []byte("invented-ü\"right")
	c.StartSudo(api.SudoOnce, done)
	c.AnswerSudo(password, done)
	c.AnswerSudo(nil, done)
	c.ReadSudo(done)
	stopped := false
	c.StopSudo(func(err error) { stopped = err == nil })
	testutil.WaitFor(t, deadline, "the answers", func() bool {
		if err := c.Sync(); err != nil {
			t.Fatal(err)
		}
		return stopped
	})
	want := []api.SudoState{
		{Status: api.SudoAsksPassword}, {Status: api.SudoOpen}, {Status: api.SudoOpen, Again: true}, {Status: api.SudoClosed},
	}
	if !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
	if len(bytes.Trim(password, "\x00")) > 0 {
		t.Error("the password stays in memory")
	}
	methods := clienttest.Methods(s.Requests())
	if len(methods) != 5 || methods[4] != api.MethodSudoStop {
		t.Errorf("%q", methods)
	}
}

func TestSudoAfterTheEnd(t *testing.T) {
	_, c := attach(t, oneSpace)
	c.Close()
	password := []byte("invented")
	c.AnswerSudo(password, func(_ api.SudoState, err error) {
		if !errors.Is(err, ErrClosed) {
			t.Error(err)
		}
	})
	if password[0] != 0 {
		t.Error("the password stays in memory")
	}
}
