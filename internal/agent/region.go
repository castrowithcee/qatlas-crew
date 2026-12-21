package agent

import (
	"strconv"
	"strings"
)

// Input is what the rules look at: the screen and the two strings a program
// reports through its terminal title and progress sequences.
type Input struct {
	Screen, OSCTitle, OSCProgress string
}

const maxTopLines = 1<<16 - 1

var plainRegions = map[string]bool{
	"whole_recent": true, "after_last_prompt_marker": true, "before_current_prompt_marker": true,
	"whole_recent_without_current_prompt_marker": true, "current_prompt_block_marker": true,
	"after_current_prompt_block_marker": true, "prompt_box_body": true, "above_prompt_box": true,
	"last_non_empty_above_prompt_box": true, "after_last_horizontal_rule": true,
	"osc_title": true, "osc_progress": true,
}

// validRegion reports whether spec (already trimmed) names a region.
func validRegion(spec string) bool {
	if plainRegions[spec] {
		return true
	}
	_, ok := countArg(spec, "bottom_lines")
	_, ok2 := countArg(spec, "bottom_non_empty_lines")
	_, ok3 := topLinesCount(spec)
	return ok || ok2 || ok3
}

// countArg parses "name(N)". Like Rust's usize parser it allows a leading +.
func countArg(spec, name string) (int, bool) {
	arg, ok := strings.CutPrefix(spec, name+"(")
	if !ok {
		return 0, false
	}
	arg, ok = strings.CutSuffix(arg, ")")
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(arg, "+"), 10, 63)
	return int(n), err == nil
}

// topLinesCount parses "top_non_empty_lines(N)": canonical, positive, bounded.
func topLinesCount(spec string) (int, bool) {
	arg, ok := strings.CutPrefix(spec, "top_non_empty_lines(")
	if !ok {
		return 0, false
	}
	arg, ok = strings.CutSuffix(arg, ")")
	if !ok || arg == "" || arg[0] == '0' {
		return 0, false
	}
	for _, c := range arg {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(arg, 10, 63)
	return int(n), err == nil && n <= maxTopLines
}

// regionText cuts the part of the input a rule looks at.
func regionText(in Input, spec string) string {
	spec = strings.TrimSpace(spec)
	switch spec {
	case "osc_title":
		return in.OSCTitle
	case "osc_progress":
		return in.OSCProgress
	}
	if text, ok := namedRegion(in.Screen, spec); ok {
		return text
	}
	if n, ok := countArg(spec, "bottom_lines"); ok {
		return bottomLines(in.Screen, n)
	}
	if n, ok := countArg(spec, "bottom_non_empty_lines"); ok {
		return bottomNonEmptyLines(in.Screen, n)
	}
	if n, ok := topLinesCount(spec); ok {
		return topNonEmptyLines(in.Screen, n)
	}
	return ""
}

func namedRegion(c, spec string) (string, bool) {
	switch spec {
	case "whole_recent":
		return c, true
	case "after_last_prompt_marker":
		return afterLastPromptMarker(c), true
	case "before_current_prompt_marker":
		return beforeCurrentPromptMarker(c), true
	case "whole_recent_without_current_prompt_marker":
		if _, ok := currentPromptIndex(splitLines(c)); ok {
			return "", true
		}
		return c, true
	case "current_prompt_block_marker":
		return currentPromptBlockMarker(c), true
	case "after_current_prompt_block_marker":
		return afterCurrentPromptBlockMarker(c), true
	case "prompt_box_body":
		return promptBoxBody(c), true
	case "above_prompt_box":
		return abovePromptBox(c), true
	case "last_non_empty_above_prompt_box":
		return lastNonEmptyLine(abovePromptBox(c)), true
	case "after_last_horizontal_rule":
		return afterLastHorizontalRule(c), true
	}
	return "", false
}

// splitLines is Rust's str::lines: split at \n, drop a \r before it, and no
// empty line after a final \n.
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, "\n")
	last := len(parts) - 1
	for i := 0; i < last; i++ {
		parts[i] = strings.TrimSuffix(parts[i], "\r")
	}
	if parts[last] == "" {
		parts = parts[:last]
	}
	return parts
}

// lineStart is herdr's offset of line index: every line counts as its bytes
// plus one, capped at the text. Windows line ends make it drift, as in herdr.
func lineStart(content string, lines []string, index int) int {
	n := 0
	for _, l := range lines[:min(index, len(lines))] {
		n += len(l) + 1
	}
	return min(n, len(content))
}

func fromLine(content string, lines []string, index int) string {
	return content[lineStart(content, lines, index):]
}

func isBlank(line string) bool { return strings.TrimSpace(line) == "" }

func bottomLines(content string, count int) string {
	lines := splitLines(content)
	return fromLine(content, lines, max(len(lines)-count, 0))
}

func bottomNonEmptyLines(content string, count int) string {
	lines := splitLines(content)
	start, seen := -1, 0
	for i := len(lines) - 1; i >= 0 && seen < count; i-- {
		if !isBlank(lines[i]) {
			start, seen = i, seen+1
		}
	}
	if start < 0 {
		return ""
	}
	return fromLine(content, lines, start)
}

func topNonEmptyLines(content string, count int) string {
	lines := splitLines(content)
	end, seen := -1, 0
	for i := 0; i < len(lines) && seen < count; i++ {
		if !isBlank(lines[i]) {
			end, seen = i, seen+1
		}
	}
	if end < 0 {
		return ""
	}
	return content[:lineStart(content, lines, end+1)]
}

func lastNonEmptyLine(content string) string {
	lines := splitLines(content)
	for i := len(lines) - 1; i >= 0; i-- {
		if !isBlank(lines[i]) {
			return lines[i]
		}
	}
	return ""
}
