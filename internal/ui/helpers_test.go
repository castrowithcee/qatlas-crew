package ui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/clipboard"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const deadline = 30 * time.Second

const (
	left = sideDefault
	wide = 80 + left // a terminal with 80 columns beside the sidebar
)

// fixture is a user interface connected to an imitated server.
type fixture struct {
	t      *testing.T
	server *clienttest.Server
	client *client.Client
	model  *Model
	clock  *clock
	bells  int
	raws   []string // other sequences for the terminal
	copies []string // what the clipboard of the terminal got
	local  []string // what that of this machine got
}

// start is a user interface in the wide view, also in the small terminals the
// tests of its parts use.
func start(t *testing.T, width, height int, setup func(*state.Session)) *fixture {
	t.Helper()
	return startSide(t, width, height, &Sidebar{Narrow: func() int { return 0 }}, setup)
}

func startSide(t *testing.T, width, height int, side *Sidebar, setup func(*state.Session), lacks ...string) *fixture {
	t.Helper()
	return startOn(t, "", width, height, side, setup, lacks...)
}

// startOn is startSide with a server that names its operating system.
func startOn(t *testing.T, os string, width, height int, side *Sidebar, setup func(*state.Session), lacks ...string) *fixture {
	t.Helper()
	server, conn := clienttest.StartOn(t, os, setup, lacks...)
	room := PaneRoom(width, height, side)
	c, err := client.Attach(conn, room, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	f := &fixture{t: t, server: server, client: c, model: NewModel(c, room, side, nil), clock: &clock{t: time.Unix(1000, 0)}}
	f.readKeys(ownBindings)
	f.model.now = f.clock.now
	f.model.tip.Delay, f.model.tip.Stay = time.Nanosecond, time.Nanosecond // a test that moves the pointer does not wait
	// Tests send the messages of waits themselves.
	f.model.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	f.model.copy = func(text string) { f.local = append(f.local, text) }
	f.model.image.read = func() ([]byte, error) { return nil, clipboard.ErrNoImage }
	f.model.router = NewRouter(f.clock.now)
	f.send(tea.WindowSizeMsg{Width: width, Height: height})
	f.settle()
	server.Requests()
	return f
}

// ownBindings are the settings of a user who has bound a key after the prefix
// for most actions, those of herdr, and one for the prompt. Most tests press
// them; factoryBindings are what everybody else has.
//
//go:embed testdata/config_own_keys.yaml
var ownBindings string

const factoryBindings = "format: 1\n"

// readKeys takes the keys of a settings file.
func (f *fixture) readKeys(text string) {
	f.t.Helper()
	cfg, probs := config.Parse("config.yaml", []byte(text))
	if len(probs) != 0 {
		f.t.Fatal(probs)
	}
	if f.model.side.Prompts == nil {
		f.model.side.Prompts = &Prompts{}
	}
	f.model.side.Prompts.Key, f.model.side.Prompts.Keys = func() string { return cfg.PromptKey }, cfg.Keymap
}

// lists reports that the list of actions is open.
func (f *fixture) lists() bool {
	list, ok := f.model.pop.(*searchList)
	return ok && list.scope != nil
}

// send passes messages to the model and counts the bells it asks for.
func (f *fixture) send(msgs ...tea.Msg) {
	for _, m := range msgs {
		_, cmd := f.model.Update(m)
		f.run(cmd)
	}
}

func (f *fixture) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch m := cmd().(type) {
	case tea.RawMsg:
		if m.Msg == "\a" {
			f.bells++
		} else {
			f.raws = append(f.raws, fmt.Sprint(m.Msg))
		}
	case told, ownTold, sounded, updateSeen, updateLooked, imageRead, textRead, snippetClip, putClip, chosenMsg, shownMsg, droppedFiles, doctorMsg, sessionMsg, previewMsg, syncedMsg, lookedMsg, favoritesRead, offeredMsg, programsFound:
		f.send(m)
	case tea.BatchMsg:
		for _, c := range m {
			f.run(c)
		}
	default:
		switch fmt.Sprintf("%T", m) {
		case "snippetmanage.loadedMsg", "snippetmanage.doneMsg":
			f.send(m)
		case "tea.setClipboardMsg":
			f.copies = append(f.copies, fmt.Sprint(m))
		case "tui.editorColored":
			f.send(m)
		}
	}
}

// settle takes in everything until the server has answered all requests.
func (f *fixture) settle() {
	f.t.Helper()
	received := f.server.Received()
	// Answers may cause further requests. One sent in a round may reach the server in the next and be answered in the
	// one after that.
	for quiet := 0; quiet < 3; quiet++ {
		answered := false
		f.client.Call(api.MethodStateGet, nil, func(json.RawMessage, error) { answered = true })
		testutil.WaitFor(f.t, deadline, "the answers", func() bool {
			f.send(wakeMsg{})
			if f.model.err != nil {
				f.t.Fatal(f.model.err)
			}
			return answered
		})
		if now := f.server.Received(); now != received {
			received, quiet = now, -1
		}
	}
}

// requests settles and returns what the server got since the last call, as
// "method params".
func (f *fixture) requests() []string {
	f.t.Helper()
	f.settle()
	var out []string
	for _, r := range f.server.Requests() {
		out = append(out, strings.TrimSpace(r.Method+" "+r.Params))
	}
	return out
}

func (f *fixture) want(want ...string) {
	f.t.Helper()
	if got := f.requests(); !slices.Equal(got, want) {
		f.t.Errorf("got\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// paneIDs lists the pane of each group of the space in view.
func (f *fixture) paneIDs() []state.ID { return groupPanes(f.client) }

func groupPanes(c *client.Client) (ids []state.ID) {
	sp, _ := c.Tab()
	for _, st := range sp.Stacks() {
		i := slices.IndexFunc(sp.Tabs, func(t *state.Tab) bool { return t.ID == c.ActiveTab(st.ID) })
		ids = append(ids, sp.Tabs[i].Pane.ID)
	}
	return ids
}

// snapshot compares the screen with a file: its text and, below, a letter for
// the style of each cell. QCREW_SNAP_UPDATE=1 rewrites the file first.
func (f *fixture) snapshot(name string) {
	f.t.Helper()
	f.settle()
	f.compare(name)
}

// compare is snapshot of the screen as it is.
func (f *fixture) compare(name string) {
	f.t.Helper()
	if !f.model.narrow() {
		for _, problem := range f.untipped() {
			f.t.Error(problem)
		}
	}
	v := f.model.View()
	screen := uv.NewScreenBuffer(f.model.width, f.model.height)
	screen.Method = f.model.method
	uv.NewStyledString(v.Content).Draw(screen, screen.Bounds())

	var text, styles, legend strings.Builder
	letters := map[string]rune{"": '.'}
	for _, line := range screen.Lines {
		text.WriteByte('|')
		styles.WriteByte('|')
		for _, cell := range line {
			if cell.Width == 0 {
				styles.WriteByte(' ')
				continue
			}
			text.WriteString(cell.Content)
			s := ""
			if !cell.Style.IsZero() {
				s = cell.Style.String()
			}
			if _, ok := letters[s]; !ok {
				letters[s] = rune('a' + len(letters) - 1)
				fmt.Fprintf(&legend, "%c %q\n", letters[s], s)
			}
			styles.WriteRune(letters[s])
		}
		text.WriteString("|\n")
		styles.WriteString("|\n")
	}
	got := fmt.Sprintf("%s\n%s\n%scursor %s\n", text.String(), styles.String(), legend.String(), f.cursorText(v))

	file := filepath.Join("testdata", name+".txt")
	if os.Getenv("QCREW_SNAP_UPDATE") == "1" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		f.t.Fatal(err)
	}
	if got != string(want) {
		f.t.Errorf("%s differs, got\n%s\nwant\n%s", file, got, want)
	}
	for _, line := range strings.Split(v.Content, "\n") {
		if w := f.model.method.StringWidth(line); w > f.model.width {
			f.t.Errorf("a line is %d columns wide: %q", w, ansi.Strip(line))
		}
	}
}

// cursorText describes the visible cursor: that of the renderer, or that of a
// program, whose style the model sets itself.
func (f *fixture) cursorText(v tea.View) string {
	if c := v.Cursor; c != nil {
		return fmt.Sprintf("%d,%d shape %d blink %t", c.X, c.Y, c.Shape, c.Blink)
	}
	at := f.model.host.now
	if at == nil || !at.visible {
		return "none"
	}
	shape := map[int]tea.CursorShape{3: tea.CursorUnderline, 4: tea.CursorUnderline,
		5: tea.CursorBar, 6: tea.CursorBar}[at.style]
	return fmt.Sprintf("%d,%d shape %d blink %t", at.x, at.y, shape, at.style%2 == 1)
}
