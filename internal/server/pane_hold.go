package server

import (
	"bytes"
	"encoding/gob"
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/pty/holder"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const (
	// checkpointEvery is how much output comes between two checkpoints. It
	// stays well below what the holder keeps, see holder.DefaultHistory.
	checkpointEvery = 512 << 10
	// checkpointPause is the pause after a checkpoint as a multiple of its
	// duration. A flood of output may get ahead of the checkpoints: the start
	// of it is then lost for the next server.
	checkpointPause = 20
	// checkpointRoom is for what a checkpoint holds beside the emulator.
	checkpointRoom = 16 << 10
	// redrawPause is how long a program gets to notice a size before the next
	// one. Many redraw only if the size has really changed.
	redrawPause = 300 * time.Millisecond
	// maxPartial bounds what is skipped of a sequence whose start is lost.
	maxPartial = 4096
)

// errLost is what the user reads when the holder has gone away.
var errLost = errors.New("the connection to the program was lost. Close the pane, or use qcrew session restart to connect again")

// trail is what a pane needs to be continued by another server. It is guarded
// by pane.mu.
type trail struct {
	pos   uint64            // output the emulator has taken
	saved uint64            // pos of the last checkpoint
	said  *vt.ProgramStatus // last report of the program about itself
	due   chan struct{}     // capacity 1: time for a checkpoint
	owed  bool              // the screen was cleared, so one is due at any pos
	// failed is true once a failed checkpoint was logged.
	failed bool
	// restored is true until the holder has what was there before all output.
	restored bool
}

// add notes output that the emulator has taken.
func (t *trail) add(n int, reports []vt.ProgramStatus) {
	if len(reports) > 0 {
		t.said = &reports[len(reports)-1]
	}
	if t.pos += uint64(n); t.isDue() {
		poke(t.due)
	}
}

func (t *trail) isDue() bool { return t.restored || t.pos-t.saved >= checkpointEvery }

// checkpoint is the state the holder keeps for the next server. gob skips
// fields that one side does not know.
type checkpoint struct {
	Emulator        []byte
	Title, Progress string // see agent.Signals
	Said            *vt.ProgramStatus
}

// reach connects to the holder. It returns the program of the pane if the
// holder has it, else it sets starter to start one there.
func (p *pane) reach(starter *pty.Starter) (pty.Terminal, pty.Size, error) {
	c, err := p.s.holder()
	if err != nil {
		return nil, pty.Size{}, err
	}
	if p.launch.resume {
		t, size, err := p.resume(c)
		if err == nil {
			return t, size, nil
		}
		if !errors.Is(err, holder.ErrNoProgram) {
			return nil, pty.Size{}, err
		}
	}
	p.agentLost()
	*starter = c.Starter(string(p.id))
	return nil, pty.Size{}, nil
}

// resume connects to the program that the pane had under the server before,
// and rebuilds its screen. It returns the size the program has, and
// holder.ErrNoProgram if there is none.
func (p *pane) resume(c *holder.Client) (*holder.Terminal, pty.Size, error) {
	// One at a time: a repetition that ends the server takes no other screen
	// with it.
	p.s.held.replay.Lock()
	defer p.s.held.replay.Unlock()
	t, r, err := c.Attach(string(p.id))
	if err != nil {
		return nil, pty.Size{}, err
	}
	size, err := p.replay(r)
	if err == nil {
		err = t.Confirm()
	}
	if err != nil {
		t.Detach()
		return nil, pty.Size{}, err
	}
	p.s.log.Info("program continued", "pane", p.id, "lost", r.Lost, "withheld", r.Withheld)
	return t, size, nil
}

// replay repeats output the program has printed before. Replies to it are
// dropped, because the program has had them, and nothing of it reaches the
// user a second time but the title, the directory and the last status.
func (p *pane) replay(r *holder.Replay) (pty.Size, error) {
	p.redraw = r.Lost > 0 || r.Withheld
	emu, events := p.load(r.State)
	if emu == nil {
		var err error
		if emu, err = vt.New(r.Size.Cols, r.Size.Rows, p.s.scrollbackLines()); err != nil {
			return pty.Size{}, err
		}
	}
	p.open(emu)
	// The files of this output were read and removed when it was new.
	emu.HoldSources(true)
	defer emu.HoldSources(false)
	// A holder or a server of an earlier version names no cell size.
	size, partial := r.Size.WithCell(int(r.Size.CellWidth), int(r.Size.CellHeight)), r.Lost > 0
	p.mu.Lock()
	_, err := p.fit(size) // a saved screen has no cell size
	p.mu.Unlock()
	if err != nil {
		return size, err
	}
	for _, step := range r.Steps {
		if step.Size != (pty.Size{}) {
			size = step.Size.WithCell(int(step.Size.CellWidth), int(step.Size.CellHeight))
			p.mu.Lock()
			_, err := p.fit(size)
			p.mu.Unlock()
			if err != nil {
				return size, err
			}
			continue
		}
		if partial {
			partial, step.Data = false, afterGap(step.Data)
		}
		out, _ := p.take(step.Data)
		events = append(events, out.Events...)
	}
	p.mu.Lock()
	p.trail.pos, p.trail.saved = r.End, r.Pos
	said, alt := p.trail.said, emu.Modes().Alternate
	p.mu.Unlock()
	for _, e := range events {
		p.note(e)
	}
	if said != nil {
		p.reported([]vt.ProgramStatus{*said})
	}
	p.setAlternate(alt)
	p.outputs.Add(1)
	return size, nil
}

// load returns the emulator of a checkpoint, nil if there is none that this
// version can use.
func (p *pane) load(b []byte) (*vt.Emulator, []vt.Event) {
	if len(b) == 0 {
		return nil, nil
	}
	var c checkpoint
	err := gob.NewDecoder(bytes.NewReader(b)).Decode(&c)
	if err == nil {
		var emu *vt.Emulator
		var events []vt.Event
		if emu, events, err = vt.Restore(c.Emulator, p.s.scrollbackLines()); err == nil {
			p.mu.Lock()
			p.signals, p.trail.said = agent.Signals{Title: c.Title, Progress: c.Progress}, c.Said
			p.mu.Unlock()
			return emu, events
		}
	}
	p.s.log.Warn("the saved screen cannot be used", "pane", p.id, "err", cause(err))
	p.redraw = true
	return nil, nil
}

// afterGap skips the rest of a line or sequence whose start is missing.
func afterGap(b []byte) []byte {
	if end := bytes.IndexAny(b[:min(len(b), maxPartial)], "\n\x1b"); end >= 0 {
		return b[end:]
	}
	if len(b) > maxPartial && !bytes.ContainsFunc(b[:maxPartial], notBase64) {
		// The middle of an image, which may still go on. As a string sequence
		// the emulator ignores it to its end.
		return append([]byte("\x1b_"), b...)
	}
	return b
}

func notBase64(r rune) bool {
	return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '+' || r == '/' || r == '=')
}

// nudge makes the program draw its screen anew.
func (p *pane) nudge(term pty.Terminal, size pty.Size) {
	other := size
	if other.Rows--; other.Rows < vt.MinRows {
		other.Rows += 2
	}
	p.resize(term, other)
	select {
	case <-p.quit:
	case <-time.After(redrawPause):
		p.resize(term, size)
	}
}

// keepUp stores the screen in the holder whenever enough new output has come,
// until over is closed.
func (p *pane) keepUp(term pty.Terminal, over <-chan struct{}) {
	defer p.s.guard("checkpoints")
	t, ok := term.(*holder.Terminal)
	if !ok {
		return
	}
	for {
		select {
		case <-p.quit:
			return
		case <-over:
			return
		case <-p.trail.due:
		}
		began := time.Now()
		p.checkpoint(t)
		select {
		case <-p.quit:
			return
		case <-over:
			return
		case <-time.After(checkpointPause * time.Since(began)):
		}
	}
}

// owesCheckpoint tells that a cleared screen is not saved yet.
func (p *pane) owesCheckpoint() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.trail.owed
}

func (p *pane) checkpoint(t *holder.Terminal) {
	// One at a time: an older screen must not arrive after a newer one.
	p.saving.Lock()
	defer p.saving.Unlock()
	p.mu.Lock()
	if p.emu == nil || !p.trail.owed && !p.trail.isDue() {
		p.mu.Unlock()
		return
	}
	pos, owed := p.trail.pos, p.trail.owed
	c := checkpoint{Title: p.signals.Title, Progress: p.signals.Progress, Said: p.trail.said}
	saved, err := p.emu.Save()
	fitted := p.fitted
	p.trail.owed = owed && errors.Is(err, vt.ErrUnfinished)
	p.mu.Unlock()
	if errors.Is(err, vt.ErrUnfinished) {
		return // the next output comes back to it
	}
	if err == nil {
		c.Emulator, err = saved.Encode(holder.MaxState - checkpointRoom)
	}
	var b bytes.Buffer
	if err == nil {
		err = gob.NewEncoder(&b).Encode(c)
	}
	if err == nil {
		fitted.Cols, fitted.Rows = saved.Cols, saved.Rows
		err = t.Checkpoint(pos, b.Bytes(), fitted)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.trail.saved, p.trail.restored = pos, false
	if err != nil && !errors.Is(err, holder.ErrDisconnected) && !p.trail.failed {
		p.trail.failed = true
		p.s.log.Warn("saving a screen failed", "pane", p.id, "err", cause(err))
	}
}

// waitFor returns how the program ended, and whether instead only the
// connection to it did.
func waitFor(term pty.Terminal) (res pty.Result, disconnected bool) {
	res, err := term.Wait()
	if err != nil {
		res = pty.Result{ExitCode: -1}
	}
	return res, errors.Is(err, holder.ErrDisconnected)
}

// leave ends the pane's work but not its program.
func (p *pane) leave() {
	p.quitOnce.Do(func() {
		p.left = true
		close(p.quit)
	})
}

// letGo parts with the terminal: the program ends or, if the server leaves,
// goes on. lost means that the connection to the holder is gone.
func (p *pane) letGo(term pty.Terminal, lost bool) {
	if lost {
		p.fail("", errLost)
		<-p.quit
	}
	select {
	case <-p.quit:
		if t, ok := term.(*holder.Terminal); ok && p.left {
			p.checkpoint(t) // after a flood, such as a large image, the holder has not all of it
			t.Detach()
			p.s.log.Info("program left running", "pane", p.id)
			return
		}
	default:
	}
	err := term.Kill()
	if errors.Is(err, holder.ErrDisconnected) {
		p.s.dropPane(p.id)
		return
	}
	if err != nil {
		p.s.log.Warn("ending a program failed", "pane", p.id, "err", cause(err))
	}
}
