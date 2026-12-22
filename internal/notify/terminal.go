package notify

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// The longest title and body of a message, in characters.
const (
	maxTitle = 80
	maxBody  = 160
)

// Message builds the title and body of a message from names that come from
// programs and users: nothing in them acts on a terminal or changes the order
// of the text, and both are short.
func Message(agent, place string, k Kind) (title, body string) {
	agent = Clean(agent, maxTitle-len(k.State())-1)
	if agent == "" {
		agent = "agent"
	}
	return agent + " " + k.State(), Clean(place, maxBody)
}

// Clean removes control, formatting and direction characters and anything that
// is not text, and cuts s to most characters.
func Clean(s string, most int) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			r = ' '
		case r == utf8.RuneError || unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp,
			unicode.Bidi_Control):
			continue
		}
		if n == most {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// Sequence returns the escape sequence that has the terminal of env show a
// message, false for a terminal not known to do that. Title and body must be
// clean, see Message.
func Sequence(env func(string) string, title, body string) (string, bool) {
	var seq string
	switch backend(env) {
	case "osc9":
		if body != "" {
			title += ": " + body
		}
		seq = "\x1b]9;" + title + "\x1b\\"
	case "osc99":
		if body == "" {
			seq = "\x1b]99;;" + title + "\x1b\\"
		} else {
			seq = "\x1b]99;i=1:d=0;" + title + "\x1b\\\x1b]99;i=1:p=body;" + body + "\x1b\\"
		}
	default:
		return "", false
	}
	if env("TMUX") != "" {
		seq = "\x1bPtmux;" + strings.ReplaceAll(seq, "\x1b", "\x1b\x1b") + "\x1b\\"
	}
	return seq, true
}

func backend(env func(string) string) string {
	switch env("TERM_PROGRAM") {
	case "ghostty", "iTerm.app", "WezTerm":
		return "osc9"
	}
	if env("KITTY_WINDOW_ID") != "" {
		return "osc99"
	}
	switch term := env("TERM"); {
	case term == "xterm-kitty":
		return "osc99"
	case term == "xterm-ghostty" || strings.Contains(term, "wezterm"):
		return "osc9"
	}
	return ""
}
