package config

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The placeholders of window_title.
const (
	TitleHostname  = "hostname"
	TitleWorkspace = "workspace"
	TitleTab       = "tab"
	TitlePane      = "pane"
	TitleTerminal  = "terminal_title"
)

const defaultWindowTitle = "{hostname}: {workspace}"

// ExpandTitle replaces the placeholders in format with what value returns for them. {{ and }} stand for braces.
func ExpandTitle(format string, value func(placeholder string) string) (string, error) {
	var b strings.Builder
	for {
		i := strings.IndexAny(format, "{}")
		if i < 0 {
			b.WriteString(format)
			return b.String(), nil
		}
		b.WriteString(format[:i])
		brace, rest := format[i], format[i+1:]
		if rest != "" && rest[0] == brace {
			b.WriteByte(brace)
			format = rest[1:]
			continue
		}
		if brace == '}' {
			return "", errors.New("has a } without {")
		}
		name, after, closed := strings.Cut(rest, "}")
		if !closed {
			return "", errors.New("has a { without }")
		}
		switch name = strings.TrimSpace(name); name {
		case TitleHostname, TitleWorkspace, TitleTab, TitlePane, TitleTerminal:
			b.WriteString(value(name))
		default:
			return "", fmt.Errorf("has the unknown placeholder %q", "{"+name+"}")
		}
		format = after
	}
}

func checkTitle(format string) error {
	_, err := ExpandTitle(format, func(string) string { return "" })
	return err
}

func (c *Config) setWindowTitle(v *yaml.Node) string {
	var s string
	if err := v.Decode(&s); err != nil {
		return fmt.Sprintf("window_title must be text. Fix the value or delete the line to use %q.", c.WindowTitle)
	}
	if err := checkTitle(s); err != nil {
		return fmt.Sprintf("window_title %v. Fix the value or delete the line to use %q.", err, c.WindowTitle)
	}
	c.WindowTitle = s
	return ""
}
