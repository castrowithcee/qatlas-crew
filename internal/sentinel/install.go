package sentinel

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	thirdparty "github.com/castrowithcee/qatlas-crew/third_party"
)

const (
	programPrefix = "program-"
	gateFile      = "gate.cjs"
	entryFile     = "cc-safety-net.js"
	// exitTooOld is the exit code of the gate on a Node below its version.
	exitTooOld = 86
)

// gate checks the version inside the process that runs the check, so that no call has to start Node twice. It is
// written for any version of Node.
func gate(major int) string {
	return `'use strict';
if (parseInt(process.versions.node, 10) < ` + strconv.Itoa(major) + `) {
  process.stderr.write('v' + process.versions.node);
  process.exit(` + strconv.Itoa(exitTooOld) + `);
}
require('./` + entryFile + `');
`
}

// programFiles returns the files of the program by name.
func programFiles() (map[string][]byte, error) {
	files := map[string][]byte{gateFile: []byte(gate(minNodeMajor))}
	for name, from := range map[string]string{
		"LICENSE":      "cc-safety-net/LICENSE",
		entryFile:      "cc-safety-net/dist/bin/" + entryFile,
		"hook.js":      "cc-safety-net/dist/bin/hook.js",
		"package.json": "cc-safety-net/dist/bin/package.json",
	} {
		b, err := thirdparty.CCSafetyNet.ReadFile(from)
		if err != nil {
			return nil, err
		}
		files[name] = b
	}
	return files, nil
}

// install puts the embedded program below dir and returns its folder, which is named after its content. A new
// folder appears complete, and a changed or missing file is replaced as a whole, so calls may run side by side.
func install(dir string) (string, error) {
	files, err := programFiles()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(h, "%s\x00%d\x00", name, len(files[name]))
		h.Write(files[name])
	}
	program := filepath.Join(dir, fmt.Sprintf("%s%x", programPrefix, h.Sum(nil)[:6]))
	if _, err := os.Stat(program); err != nil {
		create(dir, program, files)
	}
	if err := repair(program, files); err != nil {
		return "", fmt.Errorf("unpack the check: %w", err)
	}
	return program, nil
}

// create moves a complete folder into place and removes those of other versions. It gives up silently, for
// instance when another call was faster: repair reports what is still missing.
func create(dir, program string, files map[string][]byte) {
	tmp, err := os.MkdirTemp(dir, "."+programPrefix+"*")
	if err != nil {
		return
	}
	defer os.RemoveAll(tmp)
	if repair(tmp, files) != nil || os.Rename(tmp, program) != nil {
		return
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if old := filepath.Join(dir, e.Name()); strings.HasPrefix(e.Name(), programPrefix) && old != program {
			_ = os.RemoveAll(old)
		}
	}
}

func repair(program string, files map[string][]byte) error {
	if err := os.MkdirAll(program, 0o700); err != nil {
		return err
	}
	for name, content := range files {
		if err := writeFile(filepath.Join(program, name), content); err != nil {
			return err
		}
	}
	return nil
}

// writeFile replaces path through a temporary file, unless it already has this content.
func writeFile(path string, content []byte) error {
	same := func() bool {
		b, err := os.ReadFile(path)
		return err == nil && bytes.Equal(b, content)
	}
	if same() {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(content)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		// Windows does not replace a file that another call is reading, which then already has the content.
		if err = os.Rename(f.Name(), path); err != nil && same() {
			return nil
		}
	}
	return err
}
