package store

import (
	"errors"
	"os"
	"path/filepath"
)

const (
	selectedFile   = "selected-machine.json"
	selectedFormat = 1
)

type selected struct {
	Machine string `json:"machine"`
}

// SelectedMachine returns the id of the saved machine that the user looked at
// last, empty for this one.
func (l Layout) SelectedMachine() (string, error) {
	var s selected
	err := ReadState(filepath.Join(l.State(), selectedFile), selectedFormat, &s)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return s.Machine, err
}

// SelectMachine remembers that machine, empty for this one.
func (l Layout) SelectMachine(id string) error {
	return WriteState(filepath.Join(l.State(), selectedFile), selectedFormat, selected{id})
}
