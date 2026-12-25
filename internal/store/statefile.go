package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// FormatError reports a state file whose format number this build does not know.
// The file is left as it is.
type FormatError struct {
	Path      string
	Got, Want int
}

func (e *FormatError) Error() string {
	return fmt.Sprintf("%s has format %d but this version of qcrew reads format %d. "+
		"The file was not changed. Update qcrew, or move the file away to start fresh.", e.Path, e.Got, e.Want)
}

type envelope struct {
	Format int             `json:"format"`
	Data   json.RawMessage `json:"data"`
}

// renameFile is replaced in tests to simulate a failure before the swap.
var renameFile = os.Rename

// ReadState decodes the state file at path into v. A missing file returns an
// error that matches os.ErrNotExist. A file with another format number returns
// a *FormatError. older are further numbers that are read as well.
func ReadState(path string, format int, v any, older ...int) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("read %s: %w. Move the file away to start fresh", path, err)
	}
	if env.Format != format && !slices.Contains(older, env.Format) {
		return &FormatError{Path: path, Got: env.Format, Want: format}
	}
	if err := json.Unmarshal(env.Data, v); err != nil {
		return fmt.Errorf("read %s: %w. Move the file away to start fresh", path, err)
	}
	return nil
}

// WriteState stores v with its format number at path through a temporary file
// and a rename, so a reader or a crash sees the old or the new file, never a
// partial one. It refuses to replace a file with an unknown format number.
// The folder of path must exist (see Layout.Ensure). known are further numbers of
// files that may be replaced.
func WriteState(path string, format int, v any, known ...int) error {
	if err := ReadState(path, format, new(json.RawMessage), known...); err != nil {
		var fe *FormatError
		if errors.As(err, &fe) {
			return err
		}
	}
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	out, err := json.Marshal(envelope{Format: format, Data: data})
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	// CreateTemp makes the file 0600, so the result is private to the user.
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	_, err = tmp.Write(out)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = renameFile(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
