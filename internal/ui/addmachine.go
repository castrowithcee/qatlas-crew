package ui

import (
	"cmp"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	addWidth  = 72
	addHeight = 22
	addTitle  = "Add machine"
)

// addMachine is the window that adds a machine: a list of the names of the ssh
// config and a form. Both keep what was typed while the other one shows.
type addMachine struct {
	list *searchList
	form *machineForm
}

// windowTabs are two tabs at the top of a window.
type windowTabs struct {
	on   int
	pick func(m *Model, i int)
}

var (
	tabLabels = [2]string{"From your ssh config", "Enter by hand"}
	tabTips   = [2]string{"Pick a machine that ssh already knows", "Type the address of the machine yourself"}
)

// key reports the keys that go to the other tab from anywhere.
func (t *windowTabs) key(k tea.Key) bool {
	return k.Mod == tea.ModCtrl && (k.Code == tea.KeyPgUp || k.Code == tea.KeyPgDown)
}

// layout puts the tabs at the top of in and returns what is left below them.
func (t *windowTabs) layout(m *Model, in Rect) ([]Rect, Rect) {
	var widths []int
	for _, label := range tabLabels {
		widths = append(widths, m.method.StringWidth(label)+2)
	}
	at, rows := flow(widths, in.X, in.Y, in.Width, 2)
	used := min(rows+1, in.Height)
	in.Y, in.Height = in.Y+used, in.Height-used
	return at, in
}

func (t *windowTabs) place(at []Rect, add func(Surface, target)) {
	for i, r := range at {
		add(Surface{ID: "tab:" + strconv.Itoa(i), Rect: r},
			target{kind: onItem, action: "tab", row: i, name: tabLabels[i], tip: tabTips[i]})
	}
}

func (t *windowTabs) draw(c *canvas, at []Rect) {
	for i, r := range at {
		style := look.Current().Button
		if i == t.on {
			style = look.Current().ButtonAccent
		}
		c.line(r.X, r.Y, r.Width, span{" " + tabLabels[i] + " ", style})
	}
}

// addMachine opens the window, at the form if the ssh config has no name.
func (m *Model) addMachine(under overlay) {
	own := m.machine.setup.config
	path := cmp.Or(own, m.side.Setup.SSHConfig)
	var hosts []remote.ConfigHost
	var unread []string
	if path != "" {
		hosts, unread = remote.ReadSSHConfig(path)
	}
	var notes []string
	if len(unread) > 0 {
		for i, p := range unread {
			unread[i] = shortPath(p)
		}
		notes = []string{"Could not read: " + strings.Join(unread, ", ")}
	}
	w := &addMachine{}
	pick := func(m *Model, i int) {
		if i == 0 {
			m.show(w.list)
		} else {
			m.show(w.form)
		}
	}
	w.list = m.hostList(own, hosts, under)
	w.list.tabs = &windowTabs{on: 0, pick: pick}
	w.list.below = []string{"User, port, key and agent come from your ssh config, now and after every change to it.",
		shortPath(path)}
	w.list.warnings = notes
	w.form = &machineForm{under: under, tabs: &windowTabs{on: 1, pick: pick}, notes: notes}
	if len(hosts) == 0 && own == "" {
		m.show(w.form)
		return
	}
	m.show(w.list)
}

// shortPath is path with ~ for the home, without what could act on the terminal.
func shortPath(path string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rest, ok := strings.CutPrefix(path, home); ok && (rest == "" || os.IsPathSeparator(rest[0])) {
			path = "~" + filepath.ToSlash(rest)
		}
	}
	return clean(path, false)
}

// hostList lists the names of the usual ssh config, or of the file own.
func (m *Model) hostList(own string, hosts []remote.ConfigHost, under overlay) *searchList {
	rows := func(m *Model, words []string, _, width int) []listRow {
		if len(hosts) == 0 {
			text := " No names in your ssh config."
			if own != "" {
				text = " No names in this file."
			}
			return []listRow{{spans: []span{{text, look.Current().Quiet}}}}
		}
		var out []listRow
		for _, h := range hosts {
			name, file := clean(h.Name, false), shortPath(h.File)
			if !holdsAll(name+" "+file, words) {
				continue
			}
			row := listRow{id: h.Name}
			style, right := uv.Style{}, file
			if slices.ContainsFunc(m.machine.all.Saved(), func(one remote.Machine) bool { return one.Target == h.Name && one.SSHConfig == own }) {
				row.id, style, right = "", look.Current().Quiet, "already added"
			}
			gap := max(width-2-m.method.StringWidth(name)-m.method.StringWidth(right), 2)
			row.spans = []span{{" " + name + strings.Repeat(" ", gap), style}, {right, look.Current().Quiet}}
			out = append(out, row)
		}
		return out
	}
	choose := func(m *Model, _ *searchList, name string) {
		if name == "" {
			return
		}
		m.pop = under
		m.relayout()
		m.client.Ordered(func() {
			r := &setupRun{host: m.side.Setup.Host(name, own), target: name, config: own, under: under}
			r.begin(m)
		})
	}
	other := func(m *Model, s *searchList, _ string) { m.show(m.configPicker(under, s)) }
	return &searchList{title: addTitle, hint: "Find a host", width: addWidth, height: addHeight, under: under, rows: rows,
		buttons: []listButton{{key: "enter", main: true, run: choose}, {label: "Other file", free: true, run: other}}}
}

// The parts of the form, as the rows of its surfaces. The first are its fields.
const (
	addAddress = iota
	addUser
	addPort
	addName
	addFields
	addConnect = addFields
	addCancel  = addFields + 1
)

var addLabels = [addFields]string{
	"Address or IP", "User, empty for the one ssh takes", "Port, empty for the one ssh takes",
	"Name in the sidebar, empty for the address",
}

// machineForm asks once for a machine that no ssh config names.
type machineForm struct {
	under  overlay
	tabs   *windowTabs
	notes  []string
	fields [addFields]renaming
	errs   [addFields]string
	focus  int
}

// sshForbidden are the characters ssh refuses in a host or user name.
const sshForbidden = "'`\"$;&<>|(){}"

func sshRefuses(s, more string) bool {
	return strings.ContainsAny(s, sshForbidden+more) || strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || harmful(r)
	})
}

// target checks the fields and makes of them what is saved. ssh takes no
// ssh:// URI with an IPv6 address, so such a one is saved as user@address.
func (f *machineForm) target() (string, bool) {
	value := func(i int) string { return strings.TrimSpace(f.fields[i].String()) }
	address, user, port := value(addAddress), value(addUser), value(addPort)
	bare := strings.TrimSuffix(strings.TrimPrefix(address, "["), "]")
	ipv6 := strings.Count(bare, ":") > 1
	if !ipv6 {
		bare = address
	}
	f.errs = [addFields]string{checkAddress(bare, ipv6), checkUser(user), checkPort(port, ipv6), checkMachineName(value(addName))}
	if i := slices.IndexFunc(f.errs[:], func(e string) bool { return e != "" }); i >= 0 {
		f.focus = i
		return "", false
	}
	if user != "" && ipv6 {
		return user + "@" + bare, true
	}
	if ipv6 {
		return bare, true
	}
	out := "ssh://"
	if user != "" {
		out += url.User(user).String() + "@"
	}
	out += strings.ReplaceAll(address, "%", "%25")
	if port != "" {
		out += ":" + port
	}
	return out, true
}

func checkAddress(address string, ipv6 bool) string {
	switch {
	case address == "":
		return "The address is missing. Type a host name or IP."
	case strings.HasPrefix(address, "-") || sshRefuses(address, `\/@?#[]`):
		return "This is not a host name or IP."
	case !ipv6 && strings.Contains(address, ":"):
		return "The address takes no port, it has its own field."
	}
	return ""
}

func checkUser(user string) string {
	if strings.HasPrefix(user, "-") || sshRefuses(user, ":") || strings.HasSuffix(user, `\`) {
		return "This is not a user name."
	}
	return ""
}

func checkPort(port string, ipv6 bool) string {
	if port == "" {
		return ""
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return "The port must be a number from 1 to 65535."
	}
	if ipv6 {
		return "An IPv6 address takes no port here, set it in your ssh config."
	}
	return ""
}

func checkMachineName(name string) string {
	if len(name) > 128 || strings.ContainsFunc(name, harmful) {
		return "The name is too long or holds control characters."
	}
	return ""
}

func (f *machineForm) connect(m *Model) {
	target, ok := f.target()
	if ok {
		if err := remote.CheckTarget(target); err != nil {
			f.errs[addAddress], ok = err.Error(), false
		}
	}
	if !ok {
		m.relayout()
		return
	}
	name := strings.TrimSpace(f.fields[addName].String())
	f.close(m)
	m.client.Ordered(func() {
		r := &setupRun{host: m.side.Setup.Host(target, ""), target: target, name: name, under: f.under}
		r.begin(m)
	})
}

func (f *machineForm) close(m *Model) {
	m.pop = f.under
	m.relayout()
}

func (f *machineForm) gone(*Model) bool { return false }

func (f *machineForm) key(m *Model, k tea.Key) {
	switch {
	case k.Code == tea.KeyEscape:
		f.close(m)
	case k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter:
		f.connect(m)
	case f.tabs.key(k):
		f.tabs.pick(m, 0)
	case k.Code == tea.KeyTab:
		by := 1
		if k.Mod&tea.ModShift != 0 {
			by = addFields - 1
		}
		f.focus = (f.focus + by) % addFields
		m.relayout()
	default:
		f.fields[f.focus].edit(m, k)
		f.errs[f.focus] = ""
		m.relayout()
	}
}

func (f *machineForm) paste(m *Model, text string) {
	f.fields[f.focus].Insert(text)
	f.errs[f.focus] = ""
	m.relayout()
}

func (f *machineForm) gesture(m *Model, t target, g Gesture) {
	switch {
	case t.kind == onItem && t.action == "" && t.row < addFields:
		if m.fieldGesture(&f.fields[t.row], g) {
			f.focus = t.row
			m.relayout()
		}
	case g.Kind != Click:
	case t.kind == onOutside:
		f.close(m)
	case g.Button != Left || t.kind != onItem:
	case t.action == "tab":
		f.tabs.pick(m, t.row)
	case t.row == addConnect:
		f.connect(m)
	case t.row == addCancel:
		f.close(m)
	}
}

type machineFormLayout struct {
	windowLayout
	tabs   []Rect
	fields [addFields]Rect // each below its label
	errs   [addFields][]messageRow
	warns  []messageRow // about the files that could not be read
	notes  []string
	noteAt int
}

func (f *machineForm) layout(m *Model) machineFormLayout {
	w := popupWindow{title: addTitle, width: addWidth, height: addHeight, fills: true, buttons: []windowButton{
		formButton("Connect", addConnect, true), formButton("Cancel", addCancel, false),
	}}
	l := machineFormLayout{windowLayout: w.layout(m)}
	var in Rect
	l.tabs, in = f.tabs.layout(m, l.content)
	l.notes = wrapped(m, "Kept by qcrew, your ssh config stays as it is. ssh still picks the key.", l.room(m))
	l.warns = m.messageRows(look.LevelWarning, l.room(m), f.notes...)
	said := len(l.warns)
	for i := range addFields {
		l.errs[i] = m.messageRows(look.LevelWarning, in.Width, f.errs[i])
		said += len(l.errs[i])
	}
	// The hint gives way to what has to be read.
	if said > 0 && addFields*(1+fieldRows)+len(l.notes)+said > in.Height {
		l.notes = nil
	}
	field := fieldHeight(in.Height, addFields*(1+fieldRows)+len(l.notes)+said)
	y := 0
	for i := range addFields {
		y++
		l.fields[i] = Rect{in.X, in.Y + y, in.Width, max(min(field, in.Height-y), 0)}
		y += field + len(l.errs[i])
	}
	l.noteAt = in.Y + y
	return l
}

func (f *machineForm) place(m *Model, add func(Surface, target)) {
	l := f.layout(m)
	l.windowLayout.place(m, add)
	f.tabs.place(l.tabs, add)
	for row, r := range l.fields {
		if r.Width > 0 && r.Height > 0 {
			add(Surface{ID: "form:" + strconv.Itoa(row), Rect: r}, target{kind: onItem, row: row})
		}
	}
}

func (f *machineForm) draw(m *Model, c *canvas) *tea.Cursor {
	l := f.layout(m)
	l.windowLayout.draw(m, c)
	f.tabs.draw(c, l.tabs)
	var cursor *tea.Cursor
	for i, r := range l.fields {
		if r.Height == 0 {
			continue
		}
		c.line(r.X, r.Y-1, r.Width, span{addLabels[i], look.Current().Quiet})
		for n, row := range l.errs[i] {
			if y := r.Y + r.Height + n; y < l.content.Y+l.content.Height {
				m.drawMessageRow(c, r.X, y, r.Width, row)
			}
		}
		if at := m.drawField(c, r, &f.fields[i], "", i == f.focus); at != nil {
			cursor = at
		}
	}
	y := l.noteAt
	for _, line := range l.notes {
		if y < l.content.Y+l.content.Height {
			c.line(l.content.X, y, l.content.Width, span{line, look.Current().Quiet})
		}
		y++
	}
	for _, row := range l.warns {
		if y < l.content.Y+l.content.Height {
			m.drawMessageRow(c, l.content.X, y, l.content.Width, row)
		}
		y++
	}
	return cursor
}
