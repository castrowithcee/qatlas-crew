package look

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// actionRef starts the item of the target of an action of the bar.
const actionRef = "\x00k"

// Action is an entry of a bar: the key that does it, which is also what a click sends, and its name. A Toolbar draws
// the name alone, with Icon before it, and shows Active as the chosen one. Desc says what it does where a list of
// actions has room for that. A click reports ID instead of Key if it is set. Gap sets it apart from the one before
// on a Toolbar, as the first of a new group.
type Action struct {
	Key, Label string
	Desc, Icon string
	ID         string
	Active     bool
	Gap        bool
	Answer     bool // it answers what is asked, so it has no icon
}

// KeyBar draws the bar below an area of height lines: a rule, then the entries in lines of at most width cells, with a
// target for each. It takes at most half of the height, giving up the rule first and then the last entries, whose keys
// still work. It draws nothing without entries.
func KeyBar(width, height int, buttons []Action) (lines []string, targets []tui.Target) {
	if len(buttons) == 0 || width <= 0 {
		return nil, nil
	}
	theme := Current()
	styles := theme.Kit
	lines = []string{styles.Render(tui.StyleBorder, strings.Repeat("─", width))}
	var line strings.Builder
	x := 0
	flush := func() {
		lines = append(lines, line.String())
		line.Reset()
		x = 0
	}
	for _, b := range buttons {
		key := styles.Truncate(" "+b.Key+" ", width)
		label := styles.Truncate(b.Label+" ", max(width-lipgloss.Width(key), 0))
		w := lipgloss.Width(key) + lipgloss.Width(label)
		if x > 0 && x+1+w > width {
			flush()
		}
		if x > 0 || width > w {
			line.WriteByte(' ')
			x++
		}
		targets = append(targets, tui.Target{
			Rect: tui.Rect{X: x, Y: len(lines), Width: w, Height: 1}, Zone: tui.ZoneRows, Item: actionRef + b.Key,
		})
		line.WriteString(theme.ButtonKey.Styled(key) + theme.Button.Styled(label))
		x += w
	}
	flush()
	return capped(lines, targets, max(height/2, 1))
}

// capped cuts the bar to limit lines.
func capped(lines []string, targets []tui.Target, limit int) ([]string, []tui.Target) {
	if len(lines) <= limit {
		return lines, targets
	}
	lines, targets = lines[1:min(limit+1, len(lines))], tui.OffsetTargets(targets, 0, -1)
	return lines, slices.DeleteFunc(targets, func(t tui.Target) bool { return t.Rect.Y >= len(lines) })
}

// Dock puts the bar at the bottom of height lines, below the content, which it cuts or fills.
func Dock(content []string, targets []tui.Target, height int, bar []string, barTargets []tui.Target) ([]string, []tui.Target) {
	room := max(height-len(bar), 0)
	content = content[:min(len(content), room)]
	for len(content) < room {
		content = append(content, "")
	}
	content = append(content, bar...)
	return content[:min(len(content), max(height, 0))], append(targets, tui.OffsetTargets(barTargets, 0, room)...)
}

// ActionClicked returns the key of the entry a click hit.
func ActionClicked(r tui.MouseResult) (key string, ok bool) {
	return strings.CutPrefix(r.Item, actionRef)
}

// TitleTarget makes a part of a title an action too.
func TitleTarget(key string, rect tui.Rect) tui.Target {
	return tui.Target{Rect: rect, Zone: tui.ZoneRows, Item: actionRef + key}
}

// Press is the key press of a button, so a click does exactly what its key does.
func Press(key string) tea.KeyPressMsg {
	var m tea.Key
	if rest, ok := strings.CutPrefix(key, "ctrl+"); ok {
		m.Mod, key = tea.ModCtrl, rest
	}
	switch key {
	case "enter":
		m.Code = tea.KeyEnter
	case "esc":
		m.Code = tea.KeyEscape
	case "delete":
		m.Code = tea.KeyDelete
	case "space":
		m.Code, m.Text = tea.KeySpace, " "
	default:
		r := []rune(key)[0]
		m.Code = r
		if m.Mod == 0 {
			m.Text = key
		}
	}
	return tea.KeyPressMsg(m)
}
