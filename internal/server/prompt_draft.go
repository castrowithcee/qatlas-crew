package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/promptedit"
)

// Texts on their way into a prompt lie in a folder of their own, as plain text
// so that a person can use them. The number of the format is in the name. A
// file goes away only when the agent shows its text: all others are the last
// copy of something.
const (
	promptFolder = "prompts"
	promptSuffix = ".v1.md"
	maxPrompts   = 64
)

var promptMu sync.Mutex

var errNoDraft = promptedit.Refusal("the text cannot be kept in a file first, so nothing was sent")

// keepPrompt stores a text and returns the file.
func (s *Server) keepPrompt(text string) (string, error) {
	if s.opts.StateDir == "" {
		return "", errNoDraft
	}
	dir, err := filepath.Abs(filepath.Join(s.opts.StateDir, promptFolder))
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	if err != nil {
		s.log.Warn("a prompt could not be kept", "err", cause(err))
		return "", errNoDraft
	}
	promptMu.Lock()
	defer promptMu.Unlock()
	kept, err := os.ReadDir(dir)
	if err == nil && len(kept) >= maxPrompts {
		return "", promptedit.Refusal(fmt.Sprintf(
			"nothing was sent: %d texts that never arrived are kept already, remove some from %s", len(kept), dir))
	}
	// CreateTemp makes the file private to the user and never takes an existing name.
	f, err := os.CreateTemp(dir, time.Now().Format("2006-01-02-150405")+"-*"+promptSuffix)
	if err != nil {
		s.log.Warn("a prompt could not be kept", "err", cause(err))
		return "", errNoDraft
	}
	_, err = f.WriteString(text)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		_ = os.Remove(f.Name())
		s.log.Warn("a prompt could not be kept", "err", cause(err))
		return "", errNoDraft
	}
	return f.Name(), nil
}

func (s *Server) dropPrompt(file string) {
	if err := os.Remove(file); err != nil {
		s.log.Warn("a kept prompt could not be removed", "err", cause(err))
	}
}
