package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSelectedMachine(t *testing.T) {
	l := Layout{Root: t.TempDir()}
	if id, err := l.SelectedMachine(); id != "" || err != nil {
		t.Errorf("at first %q, %v", id, err)
	}
	if err := l.Ensure(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"0123", ""} {
		if err := l.SelectMachine(want); err != nil {
			t.Fatal(err)
		}
		if id, err := l.SelectedMachine(); id != want || err != nil {
			t.Errorf("got %q, %v, want %q", id, err, want)
		}
	}

	path, future := filepath.Join(l.State(), selectedFile), `{"format":2,"data":{"machine":"0123"}}`
	if err := os.WriteFile(path, []byte(future), 0o600); err != nil {
		t.Fatal(err)
	}
	var fe *FormatError
	if id, err := l.SelectedMachine(); id != "" || !errors.As(err, &fe) {
		t.Errorf("a later format gives %q, %v", id, err)
	}
	if err := l.SelectMachine("4567"); !errors.As(err, &fe) {
		t.Errorf("a later format was overwritten: %v", err)
	}
	if now, err := os.ReadFile(path); err != nil || string(now) != future {
		t.Errorf("now %q, %v", now, err)
	}
}
