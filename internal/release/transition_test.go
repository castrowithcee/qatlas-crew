package release

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/transition"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// testRegister has two transitions that add a character to the file "steps". The kind says how the second one goes.
func testRegister(kind string) func(store.Layout) []transition.Transition {
	return func(l store.Layout) []transition.Transition {
		if kind == "" {
			return nil
		}
		path := filepath.Join(l.State(), "steps")
		step := func(id, char string) transition.Transition {
			return transition.Transition{ID: id, Paths: []string{path},
				Done: func(context.Context, transition.Host) (bool, error) { return false, nil },
				Apply: func(_ context.Context, h transition.Host) error {
					b, err := h.ReadFile(path)
					if err != nil && !errors.Is(err, os.ErrNotExist) {
						return err
					}
					return h.WriteFile(path, append(b, char...), 0o600)
				}}
		}
		first, second := step("one", "1"), step("two", "2")
		if kind != "ok" {
			second.Apply = func(context.Context, transition.Host) error { return errors.New("no luck") }
		}
		if kind == "stuck" {
			second.Undo = func(context.Context, transition.Host) error { return errors.New("cannot go back") }
		}
		return []transition.Transition{first, second}
	}
}

func TestTransitions(t *testing.T) {
	l := testHome(t)
	steps := filepath.Join(l.State(), "steps")
	run := func(kind string) error { return runTransitions(t.Context(), l, testRegister(kind), io.Discard) }

	if err := Transition(t.Context(), l, io.Discard); err != nil {
		t.Errorf("without transitions: %v", err)
	}
	if _, err := os.Stat(l.Root); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("without transitions something was written: %v", err)
	}

	if err := run("fail"); err == nil || transitionCode(err) != selfupdate.ExitTransitionReverted {
		t.Errorf("a failed one: %v, code %d", err, transitionCode(err))
	}
	if _, err := os.Stat(steps); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the failed run left something: %v", err)
	}
	for range 2 { // the second time there is nothing to do
		if err := run("ok"); err != nil || transitionCode(err) != 0 {
			t.Errorf("run: %v, code %d", err, transitionCode(err))
		}
		if b, err := os.ReadFile(steps); err != nil || string(b) != "12" {
			t.Errorf("made %q, %v", b, err)
		}
	}
}

func TestStuckTransition(t *testing.T) {
	l := testHome(t)
	err := runTransitions(t.Context(), l, testRegister("stuck"), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "cannot go back") || transitionCode(err) != 1 {
		t.Errorf("%v, code %d", err, transitionCode(err))
	}
	// The next run goes on.
	if err := runTransitions(t.Context(), l, testRegister("ok"), io.Discard); err != nil {
		t.Error(err)
	}
}

// Data of an unknown format stops the program instead of being changed.
func TestUnknownLogFormat(t *testing.T) {
	l := testHome(t)
	if err := os.MkdirAll(l.State(), 0o700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(l.State(), "transitions.json")
	const newer = `{"format":99,"transitions":[]}`
	if err := os.WriteFile(log, []byte(newer), 0o600); err != nil {
		t.Fatal(err)
	}
	err := runTransitions(t.Context(), l, testRegister("ok"), io.Discard)
	if !errors.Is(err, transition.ErrLogNewer) || transitionCode(err) != selfupdate.ExitTransitionReverted {
		t.Errorf("%v, code %d", err, transitionCode(err))
	}
	if b, err := os.ReadFile(log); err != nil || string(b) != newer {
		t.Errorf("the log is now %q, %v", b, err)
	}
}
