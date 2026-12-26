package doctor

import (
	"context"
	"errors"
	"os"
	"runtime"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/term"
)

// keysGrace is how long the answer about the keys may follow the one about images.
const keysGrace = 200 * time.Millisecond

// ProbeTerminal returns a Deps.Terminal that asks the terminal behind in and out as the user interface does. It
// draws nothing and puts the terminal back. It is not for a process that already has the terminal in use.
func ProbeTerminal(in, out *os.File, environ []string) func(context.Context) (TerminalFacts, error) {
	return func(ctx context.Context) (TerminalFacts, error) {
		if in == nil || out == nil || !term.IsTerminal(in.Fd()) || !term.IsTerminal(out.Fd()) {
			return TerminalFacts{}, errors.New("no terminal")
		}
		colors := tui.DetectColorProfile(out, environ)
		end, err := tea.NewProgram(probe{}, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out),
			tea.WithEnvironment(environ), tea.WithoutSignalHandler()).Run()
		p, ran := end.(probe)
		if !ran || err != nil && !errors.Is(err, tea.ErrProgramKilled) {
			return TerminalFacts{}, errors.New("the terminal cannot be asked")
		}
		facts := p.facts(runtime.GOOS)
		facts.Colors = colors
		return facts, nil
	}
}

type probe struct {
	images *tea.ImageProtocol
	keys   bool
}

type probeDone struct{}

func done(after time.Duration) tea.Cmd {
	return tea.Tick(after, func(time.Time) tea.Msg { return probeDone{} })
}

func (p probe) Init() tea.Cmd { return tea.Batch(tea.RequestImageSupport, done(terminalTimeout*3/4)) }

func (p probe) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.ImageSupportMsg:
		p.images = &msg.Protocol
		if p.keys {
			return p, tea.Quit
		}
		return p, done(keysGrace)
	case tea.KeyboardEnhancementsMsg:
		p.keys = true
		if p.images != nil {
			return p, tea.Quit
		}
	case probeDone:
		return p, tea.Quit
	}
	return p, nil
}

func (p probe) View() tea.View {
	v := tea.NewView("")
	v.KeyboardEnhancements = tea.KeyboardEnhancements{ReportEventTypes: true}
	return v
}

func (p probe) facts(goos string) TerminalFacts {
	f := TerminalFacts{Images: p.images}
	// A Windows console reports all keys by itself. Elsewhere silence only means no if the terminal answered at all.
	switch yes := p.keys || goos == "windows"; {
	case yes || p.images != nil:
		f.ExtendedKeys = &yes
	}
	return f
}
