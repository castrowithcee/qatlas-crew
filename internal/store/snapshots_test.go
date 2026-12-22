package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func snapshots(t *testing.T) (*Snapshots, *clock) {
	c := &clock{time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)}
	return &Snapshots{Dir: t.TempDir(), Format: 1, Now: c.now}, c
}

func save(t *testing.T, s *Snapshots, n int) {
	t.Helper()
	if err := s.Save([]byte(fmt.Sprintf(`{"n":%d}`, n))); err != nil {
		t.Fatal(err)
	}
}

// load returns what a new server gets, which refuses the content "bad".
func load(dir string) (got, notice string, s *Snapshots) {
	s = &Snapshots{Dir: dir, Format: 1}
	notice = s.Load(func(raw json.RawMessage) error {
		if strings.Contains(string(raw), "bad") {
			return errors.New("bad")
		}
		got = string(raw)
		return nil
	})
	return got, notice, s
}

func TestSnapshotHistory(t *testing.T) {
	s, c := snapshots(t)
	save(t, s, 1)
	save(t, s, 2) // keeps 1
	save(t, s, 3) // too soon
	if n := len(s.list(historyDir)); n != 1 {
		t.Fatalf("%d older states, want 1", n)
	}
	c.at = c.at.Add(historyGap)
	save(t, s, 1) // keeps 3
	c.at = c.at.Add(historyGap)
	save(t, s, 2) // 1 is kept already
	if n := len(s.list(historyDir)); n != 2 {
		t.Fatalf("%d older states, want 2 without duplicates", n)
	}
	for i := range maxHistory + 5 {
		c.at = c.at.Add(historyGap)
		save(t, s, 100+i)
	}
	if n := len(s.list(historyDir)); n != maxHistory {
		t.Errorf("%d older states, want %d", n, maxHistory)
	}
}

func TestUnchangedStateIsNotWritten(t *testing.T) {
	s, _ := snapshots(t)
	save(t, s, 1)
	path := filepath.Join(s.Dir, currentFile)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	save(t, s, 1)
	if _, err := os.Stat(path); err == nil {
		t.Error("an unchanged state was written")
	}
}

func TestDamagedStateFallsBack(t *testing.T) {
	s, _ := snapshots(t)
	save(t, s, 1)
	save(t, s, 2)
	current := filepath.Join(s.Dir, currentFile)
	for _, broken := range []string{`{"format":1,"data":`, `{"format":1,"data":"bad"}`, `{}`, ``, `x`} {
		if err := os.WriteFile(current, []byte(broken), 0o600); err != nil {
			t.Fatal(err)
		}
		got, notice, again := load(s.Dir)
		if got != `{"n":1}` || !strings.Contains(notice, "older state was restored") {
			t.Errorf("%q: got %q, notice %q", broken, got, notice)
		}
		if n := len(again.list(brokenDir)); n > maxBroken || n == 0 {
			t.Errorf("%d copies, want 1 to %d", n, maxBroken)
		}
		save(t, again, 2)
		if got, notice, _ := load(s.Dir); got != `{"n":2}` || notice != "" {
			t.Errorf("after saving: %q %q", got, notice)
		}
	}
}

func TestNewerFormatIsKept(t *testing.T) {
	s, c := snapshots(t)
	save(t, s, 1)
	save(t, s, 2)
	current := filepath.Join(s.Dir, currentFile)
	newer := []byte(`{"format":9,"data":{}}`)
	if err := os.WriteFile(current, newer, 0o600); err != nil {
		t.Fatal(err)
	}
	got, notice, again := load(s.Dir)
	if got != "" || !strings.Contains(notice, "format 9") {
		t.Errorf("got %q, notice %q", got, notice)
	}
	save(t, again, 3)
	if b, _ := os.ReadFile(current); string(b) != string(newer) {
		t.Errorf("the newer state is now %s", b)
	}
	// A newer older state survives the clean-up too.
	old := filepath.Join(s.Dir, historyDir, "20000101T000000.000000000Z.json")
	if err := os.WriteFile(old, newer, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(current); err != nil {
		t.Fatal(err)
	}
	for i := range maxHistory + 3 {
		c.at = c.at.Add(historyGap)
		save(t, s, 100+i)
	}
	if b, _ := os.ReadFile(old); string(b) != string(newer) {
		t.Errorf("the newer older state is now %q", b)
	}
}

func TestNotice(t *testing.T) {
	dir := t.TempDir()
	for _, want := range []string{"trouble", "", ""} {
		if err := WriteNotice(dir, want); err != nil {
			t.Fatal(err)
		}
		if got := ReadNotice(dir); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
