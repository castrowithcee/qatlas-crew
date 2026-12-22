// Package config reads the settings file. A broken setting never stops qcrew:
// the default applies and the problem is reported with its line.
package config

import (
	"errors"
	"fmt"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

// Format is the format number a settings file must carry.
const Format = 1

// Config holds all settings.
type Config struct {
	// ScrollbackLines is the number of lines each pane keeps.
	ScrollbackLines int `yaml:"scrollback_lines"`
	// FileEditor says who edits files: EditorBuiltin or EditorExternal.
	FileEditor string `yaml:"file_editor"`
}

// The values of file_editor. The external editor is the one of VISUAL or EDITOR, in a pane of its own.
const (
	EditorBuiltin  = "builtin"
	EditorExternal = "external"
)

const (
	minScrollback = 100
	maxScrollback = 1_000_000
)

// Default returns the settings used when nothing else is set.
func Default() Config { return Config{ScrollbackLines: 10000, FileEditor: EditorBuiltin} }

// Problem is one thing wrong in the settings file. Line is 0 when the whole
// file is meant.
type Problem struct {
	File string
	Line int
	Msg  string
}

func (p Problem) Error() string {
	if p.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Msg)
	}
	return fmt.Sprintf("%s: %s", p.File, p.Msg)
}

// Parse reads settings from data. It always returns usable settings: every
// setting that is missing or wrong keeps its default, and each wrong one is
// returned as a Problem. file only names the source in messages.
func Parse(file string, data []byte) (Config, []Problem) {
	cfg := Default()
	name := filepath.Base(file)
	fail := func(line int, msg string) Problem { return Problem{File: name, Line: line, Msg: msg} }

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return cfg, []Problem{fail(0, err.Error()+". Fix the syntax. Defaults are in use.")}
	}
	if doc.Kind == 0 { // empty file
		return cfg, []Problem{fail(0, fmt.Sprintf("no settings found. Add \"format: %d\". Defaults are in use.", Format))}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return cfg, []Problem{fail(root.Line, "expected a list of \"name: value\" settings. Defaults are in use.")}
	}

	var probs []Problem
	haveFormat := false
	for i := 0; i+1 < len(root.Content); i += 2 {
		k, v := root.Content[i], root.Content[i+1]
		switch k.Value {
		case "format":
			var n int
			if err := v.Decode(&n); err != nil || n != Format {
				return Default(), []Problem{fail(v.Line, fmt.Sprintf(
					"unknown format %q, this version reads format %d. The file was not changed. Update qcrew or set \"format: %d\". Defaults are in use.",
					v.Value, Format, Format))}
			}
			haveFormat = true
		default:
			if msg := set(&cfg, k.Value, v); msg != "" {
				line := v.Line
				if !known(k.Value) {
					line = k.Line
				}
				probs = append(probs, fail(line, msg))
			}
		}
	}
	if !haveFormat {
		return Default(), []Problem{fail(0, fmt.Sprintf("missing \"format: %d\". Add it as the first line. Defaults are in use.", Format))}
	}
	return cfg, probs
}

func knownEditor(name string) bool { return name == EditorBuiltin || name == EditorExternal }

func known(name string) bool { return name == "scrollback_lines" || name == "file_editor" }

// set applies one setting, or says what is wrong with it.
func set(cfg *Config, name string, v *yaml.Node) string {
	switch name {
	case "scrollback_lines":
		var n int
		if err := v.Decode(&n); err != nil || n < minScrollback || n > maxScrollback {
			return fmt.Sprintf(
				"scrollback_lines must be a whole number from %d to %d. Fix the value or delete the line to use %d.",
				minScrollback, maxScrollback, cfg.ScrollbackLines)
		}
		cfg.ScrollbackLines = n
	case "file_editor":
		var editor string
		if err := v.Decode(&editor); err != nil || !knownEditor(editor) {
			return fmt.Sprintf("file_editor must be %q or %q. Fix the value or delete the line to use %q.",
				EditorBuiltin, EditorExternal, cfg.FileEditor)
		}
		cfg.FileEditor = editor
	default:
		return fmt.Sprintf("unknown setting %q. Delete the line or check the spelling.", name)
	}
	return ""
}

// problemsError joins problems into one error, or returns nil.
func problemsError(probs []Problem) error {
	errs := make([]error, len(probs))
	for i, p := range probs {
		errs[i] = p
	}
	return errors.Join(errs...)
}

// codec lets the kit's file store handle the settings file.
func codec(file string) (decode func([]byte) (Config, error), encode func(Config) ([]byte, error), validate func(Config) error) {
	decode = func(b []byte) (Config, error) {
		cfg, probs := Parse(file, b)
		return cfg, problemsError(probs)
	}
	encode = func(c Config) ([]byte, error) {
		return yaml.Marshal(struct {
			Format int `yaml:"format"`
			Config `yaml:",inline"`
		}{Format, c})
	}
	validate = func(c Config) error {
		if c.ScrollbackLines < minScrollback || c.ScrollbackLines > maxScrollback {
			return fmt.Errorf("scrollback_lines out of range")
		}
		if !knownEditor(c.FileEditor) {
			return fmt.Errorf("file_editor unknown")
		}
		return nil
	}
	return
}
