package agent

import "strings"

// The regions around a prompt marker or a prompt box. The marker lines are
// those of Codex, which is where the rule files use them.

func isPromptLine(line string) bool { return line == "›" || strings.HasPrefix(line, "› ") }

func isBlockMarkerLine(line string) bool {
	for _, p := range []string{"•", "■", "✗", "✓"} {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	return false
}

func lastIndex(lines []string, pred func(string) bool) (int, bool) {
	for i := len(lines) - 1; i >= 0; i-- {
		if pred(lines[i]) {
			return i, true
		}
	}
	return 0, false
}

// currentPromptIndex finds the last prompt line, unless a block marker follows.
func currentPromptIndex(lines []string) (int, bool) {
	i, ok := lastIndex(lines, isPromptLine)
	if !ok {
		return 0, false
	}
	for _, l := range lines[i+1:] {
		if isBlockMarkerLine(l) {
			return 0, false
		}
	}
	return i, true
}

func afterLastPromptMarker(content string) string {
	lines := splitLines(content)
	i, ok := lastIndex(lines, isPromptLine)
	if !ok {
		return content
	}
	return fromLine(content, lines, i+1)
}

func beforeCurrentPromptMarker(content string) string {
	lines := splitLines(content)
	i, ok := currentPromptIndex(lines)
	if !ok {
		return content
	}
	return content[:lineStart(content, lines, i)]
}

func currentPromptBlockMarker(content string) string {
	lines := splitLines(content)
	i, ok := currentPromptIndex(lines)
	if !ok {
		return ""
	}
	if b, ok := lastIndex(lines[:i], isBlockMarkerLine); ok {
		return lines[b]
	}
	return ""
}

func afterCurrentPromptBlockMarker(content string) string {
	lines := splitLines(content)
	i, ok := currentPromptIndex(lines)
	if !ok {
		return ""
	}
	if b, ok := lastIndex(lines[:i], isBlockMarkerLine); ok {
		return fromLine(content, lines, b)
	}
	return ""
}

func isHorizontalRule(line string) bool {
	trimmed := strings.TrimSpace(line)
	rest := strings.TrimLeft(trimmed, "─")
	if trimmed == "" || rest == trimmed {
		return false
	}
	n := (len(trimmed) - len(rest)) / len("─")
	return strings.TrimLeftFunc(rest, isSpaceRune) == "" || n >= 3
}

// promptBoxTop finds the upper of the last two horizontal rules.
func promptBoxTop(lines []string) (int, bool) {
	found := 0
	for i := len(lines) - 1; i >= 0; i-- {
		if isHorizontalRule(lines[i]) {
			if found++; found == 2 {
				return i, true
			}
		}
	}
	return 0, false
}

func promptBoxBody(content string) string {
	lines := splitLines(content)
	top, ok := promptBoxTop(lines)
	if !ok {
		return ""
	}
	end := len(lines)
	for i := top + 1; i < len(lines); i++ {
		if isHorizontalRule(lines[i]) {
			end = i
			break
		}
	}
	return content[lineStart(content, lines, top+1):lineStart(content, lines, end)]
}

func abovePromptBox(content string) string {
	lines := splitLines(content)
	top, ok := promptBoxTop(lines)
	if !ok {
		return content
	}
	return content[:lineStart(content, lines, top)]
}

func afterLastHorizontalRule(content string) string {
	lines := splitLines(content)
	end := 0
	for i, l := range lines {
		if isHorizontalRule(l) {
			end = lineStart(content, lines, i+1)
		}
	}
	return content[end:]
}
