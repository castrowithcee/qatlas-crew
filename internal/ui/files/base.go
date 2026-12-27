package files

import (
	"encoding/json"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// refreshEvery is how often the shown folder or file is asked for again.
const refreshEvery = 2 * time.Second

// base is what the list and an open file have in common.
type base struct {
	client *client.Client
	host   ui.Host
	styles tui.Styles
	keys   *tui.Keymap
	text   tui.Translator
	after  func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	now    func() time.Time
	// SudoKeep is how long sudo stays open, one of the values of api.SudoStart.Keep, nil for five minutes.
	SudoKeep func() string

	shown bool
	beat  int // which chain of refreshes counts
	beats int
	busy  map[string]func(json.RawMessage, error) // requests under way
	cmds  []tea.Cmd                               // wait to start

	width, height int
	targets       []tui.Target  // of the last drawing
	drawn         []look.Action // the buttons of the last drawing
	bars          []ui.Bar      // those of the last drawing that the area draws
	grip          ui.BarGrip
	pick          picked   // the text selected with the mouse
	area          textArea // whose text that is
}

type tickMsg struct{ beat int }

func newBase(c *client.Client) base {
	keys := keymap()
	return base{client: c, styles: look.Styles(), keys: keys, text: texts(keys), after: tea.Tick, now: time.Now,
		busy: map[string]func(json.RawMessage, error){}}
}

// Attach implements ui.Hosted.
func (a *base) Attach(h ui.Host) { a.host = h }

// Reconnect implements ui.Reconnector.
func (a *base) Reconnect(c *client.Client) { a.client = c }

// appear takes that the area is on the screen.
func (a *base) appear() {
	a.shown = true
	a.readSudo()
	a.beat++
	a.schedule()
}

func (a *base) hide() {
	a.shown = false
	a.beat++
}

// flush hands over the commands that wait.
func (a *base) flush() tea.Cmd {
	if len(a.cmds) == 0 {
		return nil
	}
	cmd := tea.Batch(a.cmds...)
	a.cmds = nil
	return cmd
}

func (a *base) schedule() {
	beat := a.beat
	if cmd := a.after(refreshEvery, func(time.Time) tea.Msg { return tickMsg{beat} }); cmd != nil {
		a.cmds = append(a.cmds, cmd)
	}
}

// ticks reports that it is time to ask again for what is on the screen.
func (a *base) ticks(msg tickMsg) bool {
	if !a.shown || msg.beat != a.beat {
		return false
	}
	a.beats++
	a.schedule()
	return true
}

// clicked is the key or ID of the button at a click, "" for none.
func (a *base) clicked(g ui.Gesture) string {
	if g.Kind != ui.Click && g.Kind != ui.DoubleClick || g.Button != ui.Left {
		return ""
	}
	key, ok := look.ActionClicked(a.mouseMap().Hit(g.LX, g.LY))
	if !ok {
		return ""
	}
	return key
}

// takeCopy gives the clipboard what a field of the kit has copied.
func (a *base) takeCopy() {
	if text, ok := a.keys.TakeCopy(); ok {
		a.host.Copy(text)
	}
}

// HoverAt implements ui.Hoverer.
func (a *base) HoverAt(x, y int) (ui.Rect, bool) { return ui.HoverTarget(a.targets, a.bars, x, y) }

// call sends a request. While the same one is under way, only the newest done
// waits for its answer. Nothing is sent while the area is not on the screen.
func (a *base) call(method string, params any, done func(json.RawMessage, error)) {
	if !a.shown {
		return
	}
	b, err := json.Marshal(params)
	if err != nil {
		done(nil, err)
		return
	}
	id := method + string(b)
	_, under := a.busy[id]
	a.busy[id] = done
	if under {
		return
	}
	a.client.Call(method, params, func(res json.RawMessage, err error) {
		latest := a.busy[id]
		delete(a.busy, id)
		latest(res, err)
	})
}

// send is call for what has to be answered also while the area is off the
// screen, so nothing waits for an answer that never comes.
func (a *base) send(method string, params any, done func(json.RawMessage, error)) {
	a.client.Call(method, params, done)
}

type caller interface {
	call(method string, params any, done func(json.RawMessage, error))
	send(method string, params any, done func(json.RawMessage, error))
}

// ask is call with an answer of type T.
func ask[T any](a caller, method string, params any, done func(T, error)) {
	a.call(method, params, decoded(done))
}

// direct is send with an answer of type T.
func direct[T any](a caller, method string, params any, done func(T, error)) {
	a.send(method, params, decoded(done))
}

func decoded[T any](done func(T, error)) func(json.RawMessage, error) {
	return func(res json.RawMessage, err error) {
		var out T
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		done(out, err)
	}
}
