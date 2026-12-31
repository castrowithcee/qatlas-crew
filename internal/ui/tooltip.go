package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Tipper is an area with tooltips. TipAt is what is at x, y of the area as it was drawn last, placed there. For a button
// it has the sentence and the key in Tip and TipKey, and name is what Tip takes for it. A target of the kit explains
// itself and has no name.
type Tipper interface {
	TipAt(x, y int) (t tui.Target, name string, ok bool)
}

// Tip is the one rule for the tooltip of a button, for Tip and TipKey of its target. name is what its label says, or
// what its icon stands for, sentence what it does, key the key that does the same, and shown what the screen shows at
// the button. A button that shows its name needs the key alone, or the sentence without one. An icon gets its name
// first. Without name it is no button, and what it says stays.
func Tip(name, sentence, key, shown string) (text, tipKey string) {
	switch {
	case name == "":
		return sentence, key
	case hasWords(shown, name) && key != "":
		return "", key
	case hasWords(shown, name):
		return sentence, ""
	case key != "" || sentence == "":
		return name, key
	case startsWith(sentence, name):
		return sentence, ""
	}
	return name + ". " + sentence, ""
}

// hasWords reports that text holds name as whole words, whatever their case.
func hasWords(text, name string) bool {
	words := func(s string) string { return " " + strings.Join(strings.Fields(strings.ToLower(s)), " ") + " " }
	return strings.Contains(words(text), words(name))
}

// startsWith reports that the first words of sentence are name.
func startsWith(sentence, name string) bool {
	rest, ok := strings.CutPrefix(strings.ToLower(sentence), strings.ToLower(name))
	next, _ := utf8.DecodeRuneInString(rest)
	return ok && !unicode.IsLetter(next)
}

// shownAt is what the last frame, without its tooltip, shows in r.
func (m *Model) shownAt(r tui.Rect) string {
	rows := strings.Split(m.frame, "\n")
	var shown []string
	for y := max(r.Y, 0); y < min(r.Y+r.Height, len(rows)); y++ {
		shown = append(shown, ansi.Strip(ansi.Cut(rows[y], r.X, r.X+r.Width)))
	}
	return strings.Join(shown, " ")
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
	if t, ok := m.TipTarget(x, y); ok {
		targets = []tui.Target{t}
	}
	return tui.NewMouseMap(targets, true, nil)
}

// TipTarget is the button at x, y of the screen with its tooltip. Tests measure it against the rule.
func (m *Model) TipTarget(x, y int) (tui.Target, bool) {
	t, name, ok := m.ButtonAt(x, y)
	if ok && name != "" {
		t.Tip, t.TipKey = Tip(name, t.Tip, t.TipKey, m.shownAt(t.Rect))
	}
	return t, ok
}

// ButtonAt is what is at x, y of the screen, before the rule of Tip. The narrow view has no pointer.
func (m *Model) ButtonAt(x, y int) (tui.Target, string, bool) {
	s, ok := m.router.at(x, y)
	t, known := m.targets[s.ID]
	if !ok || !known || m.narrow() {
		return tui.Target{}, "", false
	}
	switch t.kind {
	case onAreaBody:
		return m.areaTip(t, s.Rect, x, y)
	case onPrompt:
		return promptTip(t.prompt, x, y)
	}
	name, text, key := m.surfaceTip(s.ID, t, s.Rect)
	at := tui.Target{Rect: tui.Rect(s.Rect), Zone: tui.ZoneRows, Item: s.ID, Tip: text, TipKey: key}
	return at, name, text != "" || key != ""
}

func (m *Model) areaTip(at target, area Rect, x, y int) (tui.Target, string, bool) {
	of := m.areaAt(at)
	if of == nil {
		return tui.Target{}, "", false
	}
	a, ok := of.Area.(Tipper)
	if !ok {
		return tui.Target{}, "", false
	}
	t, name, ok := a.TipAt(x-area.X, y-area.Y)
	t.Rect.X, t.Rect.Y = t.Rect.X+area.X, t.Rect.Y+area.Y
	return t, name, ok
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
