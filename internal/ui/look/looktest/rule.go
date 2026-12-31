package looktest

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"
)

// Tipped is the model of the screen: ButtonAt is what a tooltip is made of at x, y, TipTarget what it says.
type Tipped interface {
	tea.Model
	ButtonAt(x, y int) (t tui.Target, name string, ok bool)
	TipTarget(x, y int) (tui.Target, bool)
}

// Case is a kind of button the rule tells apart.
type Case struct{ Labeled, Keyed bool }

// word is a label, which an icon is not.
var word = regexp.MustCompile(`\p{L}{2}`)

// WantRule measures every button with a name on the screen of m against the rule of the tooltips, and counts the kinds
// it met in seen.
func WantRule(t testing.TB, m Tipped, seen map[Case]int) {
	t.Helper()
	rows := strings.Split(screenOf(m), "\n")
	met := map[string]bool{}
	for y, row := range rows {
		for x := range ansi.StringWidth(row) {
			raw, name, ok := m.ButtonAt(x, y)
			id := fmt.Sprint(raw.Rect, raw.Item)
			if !ok || name == "" || met[id] {
				continue
			}
			met[id] = true
			got, _ := m.TipTarget(x, y)
			var cells []string
			for line := raw.Rect.Y; line < min(raw.Rect.Y+raw.Rect.Height, len(rows)); line++ {
				cells = append(cells, ansi.Cut(rows[line], raw.Rect.X, raw.Rect.X+raw.Rect.Width))
			}
			shown := strings.Join(cells, " ")
			kind := Case{Labeled: whole(shown, name), Keyed: raw.TipKey != ""}
			seen[kind]++
			if problem := breaks(kind, shown, name, raw, got); problem != "" {
				t.Errorf("button %q shows %q with the tooltip %q and the key %q: %s", name, shown, got.Tip, got.TipKey,
					problem)
			}
		}
	}
}

// breaks says how the tooltip got of a button breaks the rule, "" if it does not.
func breaks(kind Case, shown, name string, raw, got tui.Target) string {
	switch {
	case got.TipKey != raw.TipKey:
		return "it has another key"
	case kind.Keyed && strings.Contains(got.Tip, "("+got.TipKey+")"):
		return "the key stands in brackets"
	case kind.Labeled:
		return labeledBreaks(kind.Keyed, raw, got)
	}
	return iconBreaks(kind.Keyed, shown, name, got)
}

func labeledBreaks(keyed bool, raw, got tui.Target) string {
	switch {
	case keyed && got.Tip != "":
		return "a labeled button with a key shows the key alone"
	case !keyed && got.Tip != raw.Tip:
		return "a labeled button without a key says its sentence alone"
	}
	return ""
}

func iconBreaks(keyed bool, shown, name string, got tui.Target) string {
	switch {
	case word.MatchString(shown) && !strings.Contains(shown, "…"):
		return "its name is not the label it shows"
	case !whole(got.Tip, name) && !strings.HasPrefix(got.Tip, name):
		return "an icon has its name first"
	case keyed && got.Tip != name:
		return "an icon with a key shows its name and the key alone"
	}
	return ""
}

// whole reports that text has name as whole words, whatever their case.
func whole(text, name string) bool {
	words := func(s string) string {
		return " " + strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
			return unicode.IsSpace(r) || r == '.' || r == ','
		}), " ") + " "
	}
	return strings.Contains(words(text), words(name))
}
