package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"go.yaml.in/yaml/v3"
)

// keySettings are the settings that hold the user's own key bindings.
var keySettings = []string{"keys", "commands"}

// ResetKeys removes the key bindings of the user and leaves every other byte of
// the file as it is. It first copies the file and returns where to. Without
// bindings, or without a file, it changes nothing and returns "".
func (f File) ResetKeys() (backup string, err error) {
	if f.Blocked != "" {
		return "", errors.New(f.Blocked)
	}
	if f.data == nil {
		return "", nil
	}
	data, removed, err := removeSettings(f.data, keySettings)
	if err != nil || !removed {
		return "", err
	}
	backup = fmt.Sprintf("%s.bak-keys-%d", f.path, time.Now().Unix())
	if err := writeNew(backup, f.data); err != nil {
		return "", fmt.Errorf("the backup cannot be written, nothing was changed: %w", err)
	}
	if _, err := f.store.SaveIfUnchanged(data, f.rev); errors.Is(err, configfile.ErrConflict) {
		return "", ErrChanged
	} else if err != nil {
		return "", err
	}
	return backup, nil
}

// writeNew writes a file that must not exist yet.
func writeNew(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	return errors.Join(err, file.Close())
}

// removeSettings returns data without the top level settings of these names and
// the lines below them. It reports whether there was any.
func removeSettings(data []byte, names []string) ([]byte, bool, error) {
	body, marked := bytes.CutPrefix(data, byteOrderMark)
	root, err := rootMapping(body)
	if err != nil {
		return nil, false, err
	}
	lines := bytes.SplitAfter(body, []byte("\n"))
	drop, found, err := mark(root, lines, names)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return data, false, nil
	}
	var out []byte
	for n, line := range lines {
		if !drop[n] {
			out = append(out, line...)
		}
	}
	if err := onlyRemoved(root, out, names); err != nil {
		return nil, false, err
	}
	if marked {
		out = append(slices.Clone(byteOrderMark), out...)
	}
	return out, true, nil
}

// mark marks the lines of the settings of these names, and reports whether
// there was any.
func mark(root *yaml.Node, lines [][]byte, names []string) (drop []bool, found bool, err error) {
	drop = make([]bool, len(lines))
	for i := 0; i+1 < len(root.Content); i += 2 {
		if !slices.Contains(names, root.Content[i].Value) {
			continue
		}
		start, end := root.Content[i].Line-1, len(lines)
		if i+2 < len(root.Content) {
			end = root.Content[i+2].Line - 1
		}
		if start < 0 || end > len(lines) || start >= end {
			return nil, false, errByHand
		}
		for end > start+1 && belongsAfter(lines[end-1], root.Column-1) {
			end--
		}
		for n := start; n < end; n++ {
			drop[n] = true
		}
		found = true
	}
	return drop, found, nil
}

// belongsAfter reports whether a line at the end of a removed block stays: it
// is empty, a comment that is not indented below the key, or a document marker.
func belongsAfter(line []byte, indent int) bool {
	text := strings.TrimRight(string(line), " \t\r\n")
	trimmed := strings.TrimLeft(text, " \t")
	return trimmed == "" || text == "..." || text == "---" ||
		(trimmed[0] == '#' && len(text)-len(trimmed) <= indent)
}

// onlyRemoved checks that data differs from before in the absence of names alone.
func onlyRemoved(before *yaml.Node, data []byte, names []string) error {
	old := slices.DeleteFunc(settings(before), func(s setting) bool { return slices.Contains(names, s.name) })
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil || len(doc.Content) == 0 {
		return errByHand
	}
	if !reflect.DeepEqual(old, settings(doc.Content[0])) {
		return errByHand
	}
	return nil
}
