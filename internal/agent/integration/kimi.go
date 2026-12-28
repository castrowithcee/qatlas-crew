package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// kimiMarks are the lines between which a block of qcrew stands in config.toml
// of Kimi Code, and how its commands are recognised.
type kimiMarks struct {
	begin, end string
	mine       func(command string) bool
}

var kimiIntegration = kimiMarks{
	begin: "# >>> qcrew kimi integration",
	end:   "# <<< qcrew kimi integration",
	mine:  func(command string) bool { return strings.Contains(command, "qcrew-agent-state") },
}

const (
	kimiQuestion  = "^AskUserQuestion$"
	kimiOtherTool = "^(?!AskUserQuestion$).*$"
)

// kimiEvents are the hooks of Kimi Code, each with its matcher and the action
// the script gets.
var kimiEvents = []struct{ event, matcher, action string }{
	{sessionStart, "", "session"},
	{"UserPromptSubmit", "", "working"},
	{"PreToolUse", kimiOtherTool, "working"},
	{"PreToolUse", kimiQuestion, "blocked"},
	{"PostToolUse", kimiQuestion, "working"},
	{"PostToolUseFailure", kimiQuestion, "working"},
	{"SubagentStart", "", "working"},
	{"PreCompact", "", "working"},
	{"PermissionRequest", "", "blocked"},
	{"PermissionResult", "", "working"},
	{"Stop", "", "idle"},
	{"Interrupt", "", "idle"},
}

func kimiSettings(_ Env, dir, command string, remove bool) (settingsPlan, error) {
	return one(planKimi(dir, kimiBlock(command), kimiIntegration, remove))
}

func planKimi(dir, block string, marks kimiMarks, remove bool) (*edit, error) {
	return planFile(filepath.Join(dir, "config.toml"), remove,
		func(file []byte) ([]byte, error) { return setKimiBlock(file, block, marks) },
		func(file []byte) ([]byte, error) { return setKimiBlock(file, "", marks) })
}

// tomlQuote returns s as a TOML basic string, which a JSON string is.
func tomlQuote(s string) string {
	text, _ := json.Marshal(s)
	return string(text)
}

// kimiBlock is the block of the integration, with "\n" as line break.
func kimiBlock(command string) string {
	quote := tomlQuote
	var b strings.Builder
	b.WriteString(kimiIntegration.begin + "\n")
	for _, h := range kimiEvents {
		fmt.Fprintf(&b, "[[hooks]]\nevent = %s\n", quote(h.event))
		if h.matcher != "" {
			fmt.Fprintf(&b, "matcher = %s\n", quote(h.matcher))
		}
		fmt.Fprintf(&b, "command = %s\ntimeout = 10\n\n", quote(command+" "+h.action))
	}
	b.WriteString(kimiIntegration.end + "\n")
	return b.String()
}

// setKimiBlock returns the file with block, or without one for "". All other
// bytes stay. A nil file does not exist yet.
func setKimiBlock(file []byte, block string, marks kimiMarks) ([]byte, error) {
	data, marked := bytes.CutPrefix(file, byteOrderMark)
	if err := toml.Unmarshal(data, &map[string]any{}); err != nil {
		return nil, fmt.Errorf("not valid TOML: %w", err)
	}
	from, to, err := findKimiBlock(data, marks)
	if err != nil {
		return nil, err
	}
	eol := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		eol = "\r\n"
	}
	block = strings.ReplaceAll(block, "\n", eol)
	rest := data
	if from >= 0 {
		rest = slices.Concat(data[:from], data[to:])
		if err := checkKimi(rest, data, data[from:to], marks); err != nil {
			return nil, err
		}
	}
	var out []byte
	switch {
	case block == "" && from < 0:
		return file, nil
	case block == "":
		// The blank line in front came with the block.
		head := data[:from]
		if bytes.HasSuffix(head, []byte(eol+eol)) {
			head = head[:len(head)-len(eol)]
		}
		return withMark(slices.Concat(head, data[to:]), marked), nil
	case from >= 0:
		out = slices.Concat(data[:from], []byte(block), data[to:])
	default:
		out = bytes.Clone(data)
		if len(out) > 0 {
			if !bytes.HasSuffix(out, []byte("\n")) {
				out = append(out, eol...)
			}
			out = append(out, eol...)
		}
		out = append(out, block...)
	}
	if err := checkKimi(rest, out, []byte(block), marks); err != nil {
		return nil, err
	}
	return withMark(out, marked), nil
}

// findKimiBlock returns the lines of the block, -1 without one.
func findKimiBlock(data []byte, marks kimiMarks) (from, to int, err error) {
	from, to = -1, -1
	at := 0
	for _, line := range bytes.SplitAfter(data, []byte("\n")) {
		switch string(bytes.TrimSpace(line)) {
		case marks.begin:
			if from >= 0 {
				return 0, 0, errKimiMarkers
			}
			from = at
		case marks.end:
			if from < 0 || to >= 0 {
				return 0, 0, errKimiMarkers
			}
			to = at + len(line)
		}
		at += len(line)
	}
	if from >= 0 && to < 0 {
		return 0, 0, errKimiMarkers
	}
	return from, to, nil
}

var (
	errKimiMarkers = errors.New("the marker lines of qcrew are not one pair; remove them by hand")
	errKimiBlock   = errors.New("the hooks of qcrew cannot be changed without changing other settings; " +
		"edit the block of qcrew by hand")
)

// checkKimi makes sure that with and without differ by the hooks of block only,
// all of them of qcrew: lines alone cannot tell what belongs to a table.
func checkKimi(without, with, block []byte, marks kimiMarks) error {
	var a, b, own map[string]any
	for _, v := range []struct {
		data []byte
		into *map[string]any
	}{{without, &a}, {with, &b}, {block, &own}} {
		if err := toml.Unmarshal(v.data, v.into); err != nil {
			return errKimiBlock
		}
	}
	rest, _ := a["hooks"].([]any)
	all, _ := b["hooks"].([]any)
	ours, _ := own["hooks"].([]any)
	delete(a, "hooks")
	delete(b, "hooks")
	delete(own, "hooks")
	for _, h := range ours {
		table, _ := h.(map[string]any)
		if command, _ := table["command"].(string); !marks.mine(command) {
			return errKimiBlock
		}
	}
	same := func(x, y any) bool { return reflect.DeepEqual(x, y) }
	for i := 0; i+len(ours) <= len(all); i++ {
		end := i + len(ours)
		if slices.EqualFunc(all[i:end], ours, same) &&
			slices.EqualFunc(slices.Concat(all[:i], all[end:]), rest, same) &&
			len(own) == 0 && reflect.DeepEqual(a, b) {
			return nil
		}
	}
	return errKimiBlock
}
