package ui

import (
	"bytes"
	"io"
	"os"
	"regexp"
	"runtime"
	"sync"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/term"

	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
)

// maxToken is longer than anything paletteToken matches.
const maxToken = 64

var paletteToken = regexp.MustCompile(`\x1b\[20[01]~|` + appearance.PaletteAnswer)

// paletteInput is the input of the program. It gathers the answers about the
// palette, which would be messages in one line with the keys: with a frame due
// after each of 256, a key would wait for as many frames.
//
// What it passes on is made of whole sequences, see answerHold. An answer about
// the palette leaves the input only right behind another whole one, where the
// reader of Bubble Tea is at no sequence that would then go on. The embedded
// file makes it a terminal for Bubble Tea.
type paletteInput struct {
	*os.File
	send func(tea.Msg)
	hold *answerHold

	recent  []byte // the end of what was passed on, where a token may begin
	pasting bool
	behind  bool // the input stands right behind a whole answer

	mu      sync.Mutex
	answers []tea.Msg
}

// paletteMsg says that there are answers to take.
type paletteMsg struct{ from *paletteInput }

// newProgram returns the program that shows m on out. A Windows console brings
// its own input with options.
func newProgram(m *Model, out io.Writer, asked *queries, options []tea.ProgramOption) *tea.Program {
	options = append(options, programOptions()...)
	options = append(options, tea.WithOutput(out))
	if runtime.GOOS == "windows" || !term.IsTerminal(os.Stdin.Fd()) {
		return tea.NewProgram(m, options...)
	}
	in := &paletteInput{File: os.Stdin, hold: newAnswerHold(asked)}
	m.colors.report.apart = m.colors.terminal.Palette
	p := tea.NewProgram(m, append(options, tea.WithInput(in))...)
	in.send = p.Send
	return p
}

// Read may return nothing: only the caller can wait for more, as its wait can
// be canceled. It waits itself only for what goes on if nothing follows, as no
// read would come for that.
func (p *paletteInput) Read(b []byte) (int, error) {
	// Room for what is held, and for an Escape that grows into its long form.
	room := func(used int) []byte { return b[:max(len(b)-used-len(p.hold.held)-len(kittyEscape), 1)] }
	n, err := p.File.Read(room(0))
	out := p.hold.feed(b[:n])
	for err == nil && p.hold.keyLike() && len(out)+len(p.hold.held)+len(kittyEscape) < len(b) {
		if !readable(p.Fd(), p.hold.deadline().Sub(p.hold.now())) {
			out = append(out, p.hold.expire()...)
			break
		}
		n, err = p.File.Read(room(len(out)))
		out = append(out, p.hold.feed(b[:n])...)
	}
	rest, found := p.filter(b[:copy(b, out)])
	if found {
		go p.send(paletteMsg{p}) // never holds up the keys behind
	}
	return len(rest), err
}

// filter takes answers out of b, in place, and reports whether it found any.
func (p *paletteInput) filter(b []byte) (rest []byte, found bool) {
	all := append(p.recent, b...)
	from, end, answered := len(p.recent), 0, -1
	if p.behind {
		answered = 0
	}
	rest = b[:0]
	for _, at := range paletteToken.FindAllIndex(all, -1) {
		switch token := string(all[at[0]:at[1]]); {
		case token == pasteStart:
			p.pasting = true
		case token == pasteEnd:
			p.pasting = false
		case !p.pasting:
			p.keep(uv.UnknownOscEvent(token))
			found = true
			if at[0] == answered {
				rest = append(rest, all[from:at[0]]...)
				from = at[1]
			}
			answered = at[1]
		}
		end = at[1]
	}
	rest = append(rest, all[from:]...)
	p.behind = answered == len(all)
	p.recent = bytes.Clone(all[max(end, len(all)-maxToken):])
	return rest, found
}

func (p *paletteInput) keep(answer tea.Msg) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.answers = append(p.answers, answer)
}

func (p *paletteInput) take() []tea.Msg {
	p.mu.Lock()
	defer p.mu.Unlock()
	answers := p.answers
	p.answers = nil
	return answers
}
