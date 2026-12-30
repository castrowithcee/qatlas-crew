package ui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Tipper is an area with tooltips. TipAt is the button at x, y of the area as it was drawn last, placed there, with
// Tip set. A target of the kit explains itself.
type Tipper interface {
	TipAt(x, y int) (tui.Target, bool)
}

// Tip is the tooltip of a button, for Tip and TipKey of its target: a sentence and the key that does the same. Where
// width cells cannot show the label of the button, its name goes before the sentence.
func Tip(label, sentence, key string, width int) (text, tipKey string) {
	switch {
	case sentence == "":
		return "", ""
	case label != "" && width < lipgloss.Width(label)+2:
		sentence = label + ". " + sentence
	}
	return sentence, key
}

// tipTexts translates what the kit's own targets say, such as the buttons of the find bar of an editor.
var tipKeys, tipTexts = func() (*tui.Keymap, tui.Translator) {
	keys, _ := look.EditorKeys()
	texts, err := tui.NewTranslator(i18n.English, i18n.Catalogs[tui.TextID]{}, keys)
	if err != nil {
		panic(err)
	}
	return keys, texts
}()

// tipMap holds the button under x, y, none while no tooltip may show there.
func (m *Model) tipMap(x, y int) *tui.MouseMap {
	var targets []tui.Target
	if t, ok := m.tipTarget(x, y); ok {
		targets = []tui.Target{t}
	}
	return tui.NewMouseMap(targets, true, nil)
}

// tipTarget is the button at x, y of the screen with its tooltip. The narrow view has no pointer.
func (m *Model) tipTarget(x, y int) (tui.Target, bool) {
	s, ok := m.router.at(x, y)
	t, known := m.targets[s.ID]
	if !ok || !known || m.narrow() {
		return tui.Target{}, false
	}
	switch t.kind {
	case onAreaBody:
		return m.areaTip(t, s.Rect, x, y)
	case onPrompt:
		return promptTip(t.prompt, x, y)
	}
	text, key := m.surfaceTip(s.ID, t, s.Rect)
	return tui.Target{Rect: tui.Rect(s.Rect), Zone: tui.ZoneRows, Item: s.ID, Tip: text, TipKey: key}, text != ""
}

func (m *Model) areaTip(at target, area Rect, x, y int) (tui.Target, bool) {
	of := m.areaAt(at)
	if of == nil {
		return tui.Target{}, false
	}
	a, ok := of.Area.(Tipper)
	if !ok {
		return tui.Target{}, false
	}
	t, ok := a.TipAt(x-area.X, y-area.Y)
	t.Rect.X, t.Rect.Y = t.Rect.X+area.X, t.Rect.Y+area.Y
	return t, ok
}

// followTip hands the tooltip a mouse event: a resting pointer brings it, everything else ends it.
func (m *Model) followTip(ev Event) {
	var msg tea.Msg = tea.MouseClickMsg{}
	if ev.Kind == Motion && ev.Button == None {
		msg = tea.MouseMotionMsg{X: ev.X, Y: ev.Y}
	}
	m.updateTip(m.tipMap(ev.X, ev.Y), msg)
}

// dropTip ends the tooltip, such as with a key.
func (m *Model) dropTip() { m.updateTip(nil, nil) }

func (m *Model) updateTip(at *tui.MouseMap, msg tea.Msg) {
	m.tip.Off = !m.side.tooltips()
	cmd, changed := m.tip.Update(at, msg)
	if cmd != nil {
		m.later = append(m.later, cmd)
	}
	m.dirty = m.dirty || changed
}

// drawTip lays the tooltip over the finished screen.
func (m *Model) drawTip(view string) string {
	return m.tip.Draw(look.Styles(), view, m.tipMap(m.pointer.x, m.pointer.y),
		tui.TooltipSpec{Keys: tipKeys, Input: tui.InputText, Text: tipTexts, Width: m.width, Height: m.height})
}

// underTip reports a cell the tooltip covers, where no cursor must show.
func (m *Model) underTip(x, y int) bool {
	return len(m.tip.Pictures([]tea.Image{{X: x, Y: y}})) == 0
}
