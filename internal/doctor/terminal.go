package doctor

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// TerminalFacts is what is known of the terminal. A nil field is unknown.
type TerminalFacts struct {
	Colors       tui.ColorProfile
	Images       *tea.ImageProtocol
	ExtendedKeys *bool
}

// NewTerminalFacts is what follows from the answers of a terminal so far: images is nil without one, and keys says
// that it has reported extended keys.
func NewTerminalFacts(goos string, colors tui.ColorProfile, images *tea.ImageProtocol, keys bool) TerminalFacts {
	f := TerminalFacts{Colors: colors, Images: images}
	// A Windows console reports all keys by itself. Elsewhere silence only means no if the terminal answered at all.
	if yes := keys || goos == "windows"; yes || images != nil {
		f.ExtendedKeys = &yes
	}
	return f
}

func tmux(environ []string) func(context.Context, ...string) (string, error) {
	return func(ctx context.Context, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "tmux", args...)
		cmd.Env, cmd.WaitDelay = environ, tmuxTimeout
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
}

// terminalChecks asks the terminal once for all of them.
func (d Deps) terminalChecks() []kit.Check {
	var once sync.Once
	var facts TerminalFacts
	var failed string
	inTmux := envValue(d.GOOS, d.Environ, "TMUX") != ""
	ask := func(ctx context.Context) {
		once.Do(func() {
			if d.Terminal == nil {
				failed = "there is no terminal"
				return
			}
			ctx, cancel := context.WithTimeout(ctx, terminalTimeout)
			defer cancel()
			var err error
			if facts, err = d.Terminal(ctx); err != nil {
				failed = "the terminal cannot be asked"
			}
		})
	}
	check := func(id, title string, run func(context.Context, TerminalFacts, bool) []kit.Finding) kit.Check {
		return kit.Check{ID: id, Title: title, Area: AreaTerminal, Timeout: terminalTimeout + grace,
			Run: func(ctx context.Context) ([]kit.Finding, error) {
				if ask(ctx); failed != "" {
					return unchecked(title, failed), nil
				}
				return run(ctx, facts, inTmux), nil
			}}
	}
	return []kit.Check{
		check("colors", "colors", d.checkColors),
		check("clipboard", "clipboard", d.checkClipboard),
		check("images", "images", d.checkImages),
		check("keys", "extended keys", d.checkKeys),
	}
}

func (d Deps) checkColors(_ context.Context, facts TerminalFacts, inTmux bool) []kit.Finding {
	if facts.Colors == tui.ProfileTrueColor {
		return ok("colors")
	}
	next := "Use a terminal with true color. If it has it, set COLORTERM=truecolor."
	if inTmux {
		next = "Add 'set -as terminal-features \",*:RGB\"' to tmux.conf and restart tmux."
	}
	return problem(kit.SeverityWarning, "colors", "the terminal shows fewer colors than the programs may use", next)
}

// tmuxOption reads an option of tmux, "" if it cannot be read.
func (d Deps) tmuxOption(ctx context.Context, flags, name string) string {
	ctx, cancel := context.WithTimeout(ctx, tmuxTimeout)
	defer cancel()
	value, err := d.Tmux(ctx, "show-options", flags, name)
	if err != nil {
		return ""
	}
	return value
}

// takesClipboard knows the terminals that take copied text with OSC 52, which none can be asked about.
func (d Deps) takesClipboard() bool {
	env := func(name string) string { return envValue(d.GOOS, d.Environ, name) }
	term := env("TERM")
	return slices.Contains([]string{"ghostty", "iTerm.app", "WezTerm"}, env("TERM_PROGRAM")) ||
		env("KITTY_WINDOW_ID") != "" || env("WT_SESSION") != "" || term == "xterm-kitty" || term == "xterm-ghostty"
}

func (d Deps) checkClipboard(ctx context.Context, _ TerminalFacts, inTmux bool) []kit.Finding {
	const subject = "clipboard"
	if !inTmux {
		if d.takesClipboard() {
			return ok(subject)
		}
		return unchecked(subject, "the terminal does not tell whether it takes copied text, copy something to try it")
	}
	switch d.tmuxOption(ctx, "-sv", "set-clipboard") {
	case "on":
		return ok(subject)
	case "":
		return unchecked(subject, "tmux does not answer")
	}
	return problem(kit.SeverityWarning, subject, "tmux drops the text that programs copy",
		"Add 'set -s set-clipboard on' to tmux.conf and restart tmux.")
}

func (d Deps) checkImages(ctx context.Context, facts TerminalFacts, inTmux bool) []kit.Finding {
	const subject = "images"
	switch {
	case facts.Images == nil:
		return unchecked(subject, "the terminal did not answer")
	case *facts.Images == tea.ImageProtocolKitty || *facts.Images == tea.ImageProtocolSixel ||
		*facts.Images == tea.ImageProtocolITerm2:
		return ok(subject)
	}
	if inTmux {
		if v := d.tmuxOption(ctx, "-Apv", "allow-passthrough"); v != "" && v != "on" && v != "all" {
			return problem(kit.SeverityWarning, subject, "tmux does not pass images on to the terminal",
				"Add 'set -g allow-passthrough on' to tmux.conf and restart tmux.")
		}
	}
	return problem(kit.SeverityInfo, subject, "the terminal draws no images, they show as blocks",
		"Use a terminal with Kitty, iTerm2 or Sixel images if you want to see them.")
}

func (d Deps) checkKeys(ctx context.Context, facts TerminalFacts, inTmux bool) []kit.Finding {
	const subject = "extended keys"
	cause := "keys such as shift+enter arrive like plain ones"
	if inTmux {
		switch d.tmuxOption(ctx, "-sv", "extended-keys") {
		case "on", "always":
			return ok(subject)
		case "":
			return unchecked(subject, "tmux does not answer")
		}
		return problem(kit.SeverityWarning, subject, "tmux has extended keys off, "+cause,
			"Add 'set -s extended-keys on' to tmux.conf and restart tmux.")
	}
	switch {
	case facts.ExtendedKeys == nil:
		return unchecked(subject, "the terminal did not answer")
	case *facts.ExtendedKeys:
		return ok(subject)
	}
	return problem(kit.SeverityWarning, subject, "the terminal does not report them, "+cause,
		"Use a terminal with the Kitty keyboard protocol.")
}
