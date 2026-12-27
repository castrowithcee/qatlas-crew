package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

const (
	currentFile = "state.json"
	historyDir  = "history"
	brokenDir   = "unreadable"
	noticeFile  = "notice"

	maxHistory = 48
	maxBroken  = 3
	historyGap = 15 * time.Minute
	// stamp sorts by time and is a file name on every system.
	stamp = "20060102T150405.000000000Z"
)

// Snapshots keeps the saved state of one session in a folder: the current
// state, older ones and copies of files that could not be read. A file of a
// newer format is never changed, moved or removed. It is not safe for
// concurrent use.
type Snapshots struct {
	Dir    string
	Format int
	Older  []int            // further formats that are read
	Now    func() time.Time // nil for time.Now

	blocked bool
	last    []byte // the data of the current file, if it has Format
}

// read decodes the data of a file into v and returns its format.
func (s *Snapshots) read(path string, v any) (int, error) {
	err := ReadState(path, s.Format, v)
	var other *FormatError
	if errors.As(err, &other) && slices.Contains(s.Older, other.Got) {
		return other.Got, ReadState(path, other.Got, v)
	}
	return s.Format, err
}

// Last returns the data last saved or loaded, nil if there is none in Format.
func (s *Snapshots) Last() []byte { return s.last }

// Blocked reports whether Load found a file that must not be replaced, so that
// nothing is saved.
func (s *Snapshots) Blocked() bool { return s.blocked }

// Load hands the current state to use, or the newest older one that use
// accepts. The notice is for people and empty if all is well.
func (s *Snapshots) Load(use func(json.RawMessage) error) (notice string) {
	current := filepath.Join(s.Dir, currentFile)
	damaged, restored := false, ""
	for _, path := range append([]string{current}, s.list(historyDir)...) {
		var raw json.RawMessage
		saved, err := s.read(path, &raw)
		if err == nil {
			err = use(raw)
		}
		var format *FormatError
		var access *os.PathError
		switch {
		case err == nil:
			if path == current {
				s.loaded(raw, saved)
			}
			restored = path
		case errors.Is(err, os.ErrNotExist):
			continue
		case errors.As(err, &format) && format.Got > s.Format:
			if path != current {
				continue
			}
			s.blocked = true
			return fmt.Sprintf("The saved session has format %d, newer than format %d of this qcrew. "+
				"It was left unchanged and nothing is saved until qcrew is updated.", format.Got, s.Format)
		case errors.As(err, &access) || path == current && s.setAside(path) != nil:
			if path != current {
				continue
			}
			s.blocked = true
			return "The saved session cannot be read. It was left unchanged and nothing is saved."
		default:
			damaged = true
			continue
		}
		break
	}
	switch {
	case !damaged:
		return ""
	case restored == "":
		return fmt.Sprintf("The saved session could not be read and there is no older one. "+
			"A copy is in %s.", filepath.Join(s.Dir, brokenDir))
	}
	return fmt.Sprintf("The saved session could not be read. An older state was restored. A copy is in %s.",
		filepath.Join(s.Dir, brokenDir))
}

// loaded takes note of the current file. One of an older format is written again even
// if its data stays the same.
func (s *Snapshots) loaded(data []byte, format int) {
	if format == s.Format {
		s.last = data
	}
}

// setAside moves a current file that cannot be read out of the way. Older ones
// stay where they are.
func (s *Snapshots) setAside(path string) error {
	dir := filepath.Join(s.Dir, brokenDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Rename(path, filepath.Join(dir, s.now().Format(stamp)+".json")); err != nil {
		return err
	}
	s.prune(brokenDir, maxBroken)
	return nil
}

// Save stores data, which must be compact JSON, unless it is what is stored
// already or a file of a newer format is in the way.
func (s *Snapshots) Save(data []byte) error { return s.save(data, s.keep) }

// Replace is like Save for a change that is too small to keep the current state
// as an older one.
func (s *Snapshots) Replace(data []byte) error {
	return s.save(data, func() error { return nil })
}

func (s *Snapshots) save(data []byte, keep func() error) error {
	if s.blocked || bytes.Equal(data, s.last) {
		return nil
	}
	err := keep()
	if werr := WriteState(filepath.Join(s.Dir, currentFile), s.Format, json.RawMessage(data), s.Older...); werr != nil {
		return werr
	}
	s.last = data
	return err
}

// keep adds the current state to the older ones if the last of them is old
// enough and none is the same.
func (s *Snapshots) keep() error {
	var data json.RawMessage
	saved, err := s.read(filepath.Join(s.Dir, currentFile), &data)
	if err != nil {
		return nil // nothing to keep
	}
	older := s.list(historyDir)
	if len(older) > 0 {
		at, err := time.Parse(stamp, strings.TrimSuffix(filepath.Base(older[0]), ".json"))
		if age := s.now().Sub(at); err == nil && age >= 0 && age < historyGap {
			return nil
		}
	}
	for _, path := range older {
		var have json.RawMessage
		if _, err := s.read(path, &have); err == nil && bytes.Equal(have, data) {
			return nil
		}
	}
	dir := filepath.Join(s.Dir, historyDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	err = WriteState(filepath.Join(dir, s.now().Format(stamp)+".json"), saved, data)
	if err == nil {
		s.prune(historyDir, maxHistory)
	}
	return err
}

// list returns the files of a folder below Dir, the newest first.
func (s *Snapshots) list(sub string) []string {
	entries, _ := os.ReadDir(filepath.Join(s.Dir, sub))
	var out []string
	for _, e := range entries {
		if name := e.Name(); !e.IsDir() && !strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".json") {
			out = append(out, filepath.Join(s.Dir, sub, name))
		}
	}
	slices.Reverse(out) // ReadDir sorts by name
	return out
}

func (s *Snapshots) prune(sub string, keep int) {
	files := s.list(sub)
	for _, path := range files[min(keep, len(files)):] {
		var format *FormatError
		if errors.As(ReadState(path, s.Format, new(json.RawMessage)), &format) && format.Got > s.Format {
			continue
		}
		_ = os.Remove(path)
	}
}

func (s *Snapshots) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// WriteNotice stores what people should know about the session saved in dir.
// An empty text removes it.
func WriteNotice(dir, text string) error {
	path := filepath.Join(dir, noticeFile)
	if text == "" {
		if err := os.Remove(path); !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return os.WriteFile(path, []byte(text+"\n"), 0o600)
}

// ReadNotice returns the stored notice as one line, empty if there is none.
func ReadNotice(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, noticeFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, string(b[:min(len(b), 2048)])))
}
