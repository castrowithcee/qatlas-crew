package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-kit/tui/icons"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// What a click on a part of the status line is for, and statusKeys that on the button "Actions" of the menu row.
const (
	statusRepo   = "repo"
	statusFolder = "folder"
	statusKeys   = "keys"
	statusUpdate = "update"
	statusPrompt = "prompt"
	statusUnfull = "unfull"

	statusSync     = "sync"
	statusClone    = "clone"
	statusSnippets = "snippets"
)

const (
	statusGap = 2 // between the parts
	// Narrower than this a cut branch or folder says nothing.
	minStatusBranch = 8
	minStatusDir    = 8
)

// statusPart is a piece of the status line, clickable if it has an action.
type statusPart struct {
	action string
	at     Rect
	spans  []span
}

// statusText is what the status line says: its spans, which one is the branch,
// -1 for none, and the folder.
type statusText struct {
	action string
	spans  []span
	branch int
	dir    string
}

// statusParts lays out the status line in r, in full screen with the way out at its left. What does not fit beside
// that way goes.
func (m *Model) statusParts(r Rect) []statusPart {
	if !m.full || r.Height == 0 {
		return m.standParts(r)
	}
	label := " " + look.Labeled(m.iconStyles(), "Exit full screen") + " "
	exit := statusPart{action: statusUnfull, spans: []span{{label, look.Current().Accent}}}
	exit.at = Rect{r.X, r.Y, min(m.spansWidth(exit.spans), r.Width), 1}
	rest := Rect{r.X + exit.at.Width, r.Y, r.Width - exit.at.Width, 1}
	out := []statusPart{exit}
	for _, p := range m.standParts(rest) {
		if p.at.Width > 0 && p.at.X >= rest.X {
			out = append(out, p)
		}
	}
	return out
}

// standParts lays out what the status line says in r, first where right-clicks go. The words for that are the first to go
// in little room, its icon stays.
func (m *Model) standParts(r Rect) []statusPart {
	if r.Height == 0 {
		return nil
	}
	mouse := m.statusMousePart(true)
	if m.standWidth()+mouse.at.Width > r.Width {
		mouse = m.statusMousePart(false)
	}
	if mouse.at.Width == 0 {
		return m.gitParts(r)
	}
	mouse.at.X, mouse.at.Y = r.X, r.Y
	return append([]statusPart{mouse}, m.gitParts(Rect{r.X + mouse.at.Width, r.Y, r.Width - mouse.at.Width, 1})...)
}

// standWidth is the room the parts of gitParts take uncut.
func (m *Model) standWidth() int {
	text := m.statusText()
	width := 2 + m.spansWidth(text.spans) + m.method.StringWidth(text.dir)
	if len(text.spans) > 0 && text.dir != "" {
		width += statusGap
	}
	for _, p := range append([]statusPart{m.statusVersion(), m.statusTransfer(), m.statusEditPrompt()}, m.statusSnippetParts()...) {
		width += p.at.Width
	}
	return width
}

// gitParts lays out the rest of the status line in r: the stand of the focused pane on the left, only as wide as its text,
// the icons of the snippets, "Edit prompt", what is being copied and the version or the update on the right. In little
// room the folder is cut first, then the version goes, then the icons of the snippets, then the branch is cut. The
// others stay.
func (m *Model) gitParts(r Rect) []statusPart {
	text := m.statusText()
	right, transfers, prompt := m.statusVersion(), m.statusTransfer(), m.statusEditPrompt()
	clone := m.statusCloning()
	// The blanks around the text.
	all := max(r.Width-transfers.at.Width-clone.at.Width-prompt.at.Width-2, 0)
	room := max(all-right.at.Width, 0)
	if right.at.Width > r.Width || right.action == "" && m.spansWidth(text.spans) > room {
		right, room = statusPart{}, all
	}
	var snippets []statusPart
	for _, p := range m.statusSnippetParts() {
		if m.spansWidth(text.spans)+p.at.Width > room {
			break
		}
		room -= p.at.Width
		snippets = append(snippets, p)
	}
	left := statusPart{action: text.action, spans: m.fitStatus(text, room)}
	left.at = Rect{r.X + 1, r.Y, min(m.spansWidth(left.spans), room), 1}
	out := []statusPart{left}
	end := r.X + r.Width
	for _, p := range append([]statusPart{right, transfers, clone, prompt}, snippets...) {
		if p.at.Width > 0 {
			end -= p.at.Width
			p.at.X, p.at.Y = end, r.Y
			out = append(out, p)
		}
	}
	return out
}

// statusVersion is the running version, or the button that installs a newer one.
func (m *Model) statusVersion() statusPart {
	u := m.side.Updates
	if u == nil {
		return statusPart{}
	}
	out := statusPart{spans: []span{{" " + shortVersion(u.Running) + " ", look.Current().Quiet}}}
	if newer := m.side.newVersion(); newer != "" {
		label := " Update " + shortVersion(u.Running) + " → " + shortVersion(newer) + " "
		out = statusPart{action: statusUpdate, spans: []span{{label, look.Current().Accent}}}
	}
	out.at = Rect{Width: m.spansWidth(out.spans), Height: 1}
	return out
}

// statusEditPrompt is the button that opens the prompt of the focused agent, marked while that is open.
func (m *Model) statusEditPrompt() statusPart {
	if !m.promptButton() {
		return statusPart{}
	}
	style := uv.Style{}
	if m.promptOf(m.client.Focused()) != nil {
		style = look.Current().Accent
	}
	out := statusPart{action: statusPrompt, spans: []span{{" " + look.Labeled(m.iconStyles(), "Edit prompt") + " ", style}}}
	out.at = Rect{Width: m.spansWidth(out.spans), Height: 1}
	return out
}

func (m *Model) spansWidth(spans []span) (w int) {
	for _, s := range spans {
		w += m.method.StringWidth(s.text)
	}
	return w
}

// statusText is empty until the server has told about the active tab, so
// that the stand of another one never shows as its own.
func (m *Model) statusText() statusText {
	if m.inFiles() {
		return m.filesStatus()
	}
	out := statusText{branch: -1}
	at, ok := m.client.PaneGit()
	if _, tab := m.client.Tab(); !ok || tab == nil || at.Pane != tab.Key() {
		return out
	}
	out.dir = m.tilde(clean(at.Dir, false))
	switch {
	case at.Git != nil:
		out.action, out.branch = statusRepo, 1
		out.spans = repoSpans(*at.Git)
	case at.Folder != nil:
		out.action = statusFolder
		out.spans = folderSpans(*at.Folder)
	}
	return out
}

func repoSpans(g api.Git) []span {
	gap := span{text: "  "}
	out := []span{{"⎇ ", look.Current().Quiet}, {clean(g.Branch, false), uv.Style{Attrs: uv.AttrBold}}, gap}
	switch {
	case g.Files == 0:
		out = append(out, span{"clean", aheadStyle()})
	default:
		word := " changes"
		if g.Files == 1 {
			word = " change"
		}
		out = append(out, span{strconv.Itoa(g.Files) + word, changedStyle()}, span{text: " "},
			span{"+" + strconv.Itoa(g.Added), aheadStyle()}, span{text: " "}, span{"−" + strconv.Itoa(g.Removed), behindStyle()})
	}
	if g.Ahead > 0 {
		out = append(out, gap, span{"↑" + strconv.Itoa(g.Ahead) + " to push", aheadStyle()})
	}
	if g.Behind > 0 {
		out = append(out, gap, span{"↓" + strconv.Itoa(g.Behind) + " to pull", behindStyle()})
	}
	if g.Upstream && g.Ahead == 0 && g.Behind == 0 {
		out = append(out, gap, span{"pushed", look.Current().Quiet})
	}
	return out
}

func folderSpans(f api.GitFolder) []span {
	repos := " repos"
	if f.Repos == 1 {
		repos = " repo"
	}
	gap := span{text: "  "}
	return []span{
		{strconv.Itoa(f.Repos) + repos, uv.Style{Attrs: uv.AttrBold}}, gap,
		{strconv.Itoa(f.Dirty) + " with changes", changedStyle()}, gap,
		{strconv.Itoa(f.Unpushed) + " to push", aheadStyle()}, gap,
		{strconv.Itoa(f.Unpulled) + " to pull", behindStyle()},
	}
}

// fitStatus cuts the branch if the spans are wider than room, and appends the
// folder in what is left, cut at its start.
func (m *Model) fitStatus(t statusText, room int) []span {
	spans := t.spans
	if over := m.spansWidth(spans) - room; over > 0 && t.branch >= 0 {
		b := &spans[t.branch]
		b.text = m.method.Truncate(b.text, max(m.method.StringWidth(b.text)-over, minStatusBranch), "…")
	}
	left := room - m.spansWidth(spans)
	if len(spans) > 0 {
		left -= statusGap
	}
	dir, w := t.dir, m.method.StringWidth(t.dir)
	switch {
	case dir == "" || w > left && left < minStatusDir:
		return spans
	case w > left:
		dir = m.method.TruncateLeft(dir, w-left+1, "…")
	}
	if len(spans) > 0 {
		spans = append(spans, span{text: "  "})
	}
	return append(spans, span{dir, look.Current().Quiet})
}

// tilde shortens a folder below the home folder.
func (m *Model) tilde(dir string) string {
	home := strings.TrimSuffix(m.home, string(filepath.Separator))
	if home == "" {
		return dir
	}
	if rest, ok := strings.CutPrefix(dir, home); ok && (rest == "" || os.IsPathSeparator(rest[0])) {
		return "~" + rest
	}
	return dir
}

func (m *Model) drawStatusLine(c *canvas, r Rect) {
	if r.Height == 0 {
		return
	}
	c.line(r.X, r.Y, r.Width, span{m.pad("", r.Width), barFill(uv.Style{})})
	for _, p := range m.statusParts(r) {
		for i := range p.spans {
			p.spans[i].style = barFill(p.spans[i].style)
		}
		c.line(p.at.X, p.at.Y, p.at.Width, p.spans...)
		switch p.action {
		case statusUnfull:
			m.markIcons(c, p.at, look.IconZoom)
		case statusMouse:
			m.markIcons(c, p.at, look.IconMouse)
		case statusPrompt:
			m.markIcons(c, p.at, look.IconPrompt)
		case statusSync, statusSnippets:
			m.markIcons(c, p.at, icons.Check, icons.Warning, icons.CircleCross, look.IconSnippet)
		}
	}
}

// barFill is s on the fill of the buttons. A theme without one leaves the line
// bare: reversed, its colors would turn into blocks.
func barFill(s uv.Style) uv.Style {
	if b := look.Current().Button; b.Bg != nil {
		s.Bg = b.Bg
		if s.Fg == nil {
			s.Fg = b.Fg
		}
	}
	return s
}

func (m *Model) placeStatus(r Rect, add func(Surface, target)) {
	phone := m.full && m.narrow() && r.Height > 0
	if phone { // it cannot hit a small button, so the whole line leads back but for the mouse
		add(Surface{ID: statusUnfull, Rect: r}, target{kind: onUnfull})
	}
	for _, p := range m.statusParts(r) {
		switch {
		case phone && p.action != statusMouse:
		case p.action == statusUnfull:
			add(Surface{ID: statusUnfull, Rect: p.at}, target{kind: onUnfull})
		case p.action != "":
			add(Surface{ID: "status:" + p.action, Rect: p.at}, target{kind: onStatus, action: p.action})
		}
	}
}

func (m *Model) statusClick(action string) {
	switch action {
	case statusKeys:
		m.showActions()
	case statusMouse:
		m.togglePassRight(m.statusTerminal())
	case statusRepo:
		m.openArea(state.KindGit)
	case statusFolder:
		m.openArea(state.KindOverview)
	case statusUpdate:
		m.update()
	case statusPrompt:
		m.openPrompt(m.client.Focused(), nil)
	case statusTransfers:
		m.showTransfers()
	case statusClone:
		m.showClones()
	case statusSync:
		m.openSnippetSettings()
	case statusSnippets:
		m.showSnippets(m.client.Focused())
	}
}
