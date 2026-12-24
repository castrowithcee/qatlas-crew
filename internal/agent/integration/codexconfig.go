package integration

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

var (
	hooksLine      = regexp.MustCompile(`^([ \t]*hooks[ \t]*=[ \t]*)[A-Za-z]+(.*(?:\r?\n)?)$`)
	deprecatedLine = regexp.MustCompile(`^[ \t]*codex_hooks[ \t]*=`)
)

// enableCodexHooks returns config.toml with hooks = true under [features] and
// without the former codex_hooks. All other lines stay.
func enableCodexHooks(file []byte) ([]byte, error) {
	data, marked := bytes.CutPrefix(file, byteOrderMark)
	var before map[string]any
	if err := toml.Unmarshal(data, &before); err != nil {
		return nil, fmt.Errorf("not valid TOML: %w", err)
	}
	features, ok := before["features"].(map[string]any)
	if !ok && before["features"] != nil {
		return nil, errors.New(`"features" is not a table`)
	}
	_, deprecated := features["codex_hooks"]
	if features["hooks"] == true && !deprecated {
		return file, nil
	}
	out := editFeatures(string(data))
	// Lines cannot express every way TOML has, so what came of it is checked.
	want := maps.Clone(before)
	if want == nil {
		want = map[string]any{}
	}
	features = maps.Clone(features)
	if features == nil {
		features = map[string]any{}
	}
	features["hooks"] = true
	delete(features, "codex_hooks")
	want["features"] = features
	var after map[string]any
	if err := toml.Unmarshal([]byte(out), &after); err != nil || !reflect.DeepEqual(after, want) {
		return nil, errors.New("hooks cannot be switched on safely here; set hooks = true under [features] by hand")
	}
	return withMark([]byte(out), marked), nil
}

func editFeatures(content string) string {
	eol := "\n"
	if strings.Contains(content, "\r\n") {
		eol = "\r\n"
	}
	lines := strings.SplitAfter(content, "\n")
	inside, header, set := false, -1, false
	for i := 0; i < len(lines); i++ {
		if t := strings.TrimSpace(lines[i]); strings.HasPrefix(t, "[") {
			name, _, _ := strings.Cut(t, "#")
			inside = strings.TrimSpace(name) == "[features]"
			if inside && header < 0 {
				header = i
			}
			continue
		}
		switch {
		case !inside:
		case deprecatedLine.MatchString(lines[i]):
			lines = slices.Delete(lines, i, i+1)
			i--
		case hooksLine.MatchString(lines[i]):
			lines[i] = hooksLine.ReplaceAllString(lines[i], "${1}true${2}")
			set = true
		}
	}
	switch {
	case set:
	case header >= 0:
		if !strings.HasSuffix(lines[header], "\n") {
			lines[header] += eol
		}
		lines = slices.Insert(lines, header+1, "hooks = true"+eol)
	default:
		out := strings.Join(lines, "")
		if out != "" {
			if !strings.HasSuffix(out, "\n") {
				out += eol
			}
			out += eol
		}
		return out + "[features]" + eol + "hooks = true" + eol
	}
	return strings.Join(lines, "")
}
