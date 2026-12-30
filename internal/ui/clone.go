package ui

import (
	"errors"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The fields the keyboard can be in, which are also their rows.
const (
	cloneAddress = iota
	cloneMachine
	cloneDir
	cloneName
	cloneFields
)

// The buttons of the window as its rows, and the first row of the machines.
const (
	cloneGo = iota + cloneFields
	cloneCancel
	cloneTerminal
	cloneAgain
	cloneMachines = 100
)

// secretInfo is who logs in with a password, as an address that was typed may hold it.
var secretInfo = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*://)?[^/]*:[^/]*@`)

// cloneForm asks for the address of a repository and where it goes. After a refused login it shows what git said.
type cloneForm struct {
	address, dir, name renaming
	placed, named      bool // the user changed the folder or the name, so they no longer follow
	machine            string
	focus              int
	login              bool
	output             []string // of git, untrusted
	level              look.Level
	note               string
	busy               bool
	job                *cloneJob // the failed clone this shows again
}

func (m *Model) cloneRepository() { m.openClone(m.machine.now.ID, "") }

// openClone asks for a repository to clone, on the given machine if it can, into its folder dir unless that is "".
func (m *Model) openClone(machine, dir string) {
	f := &cloneForm{machine: machine}
	if !f.can(m, machine) {
		for _, v := range m.cloneViews() {
			if f.can(m, v.ID) {
				f.machine = v.ID
				break
			}
		}
	}
	if dir != "" && f.machine == machine {
		f.dir, f.placed = field(dir), true
	}
	if !f.can(m, f.machine) {
		f.level, f.note = look.LevelWarning, "No machine here can clone yet. Click one to update it."
	}
	f.suggest(m)
	m.show(f)
}

// cloneViews are the connected machines, those that cannot clone as well.
func (m *Model) cloneViews() (out []*machineView) {
	for _, v := range m.views() {
		if v.State == machines.Connected {
			out = append(out, v)
		}
	}
	return out
}

func (f *cloneForm) can(m *Model, machine string) bool {
	v, ok := m.viewOf(machine)
	return ok && v.State == machines.Connected && v.c.Can(proto.CapGitClone)
}

// place suggests the folder beside that of the shown terminal of the machine.
func (f *cloneForm) suggest(m *Model) {
	if f.placed {
		return
	}
	dir := ""
	if v, ok := m.viewOf(f.machine); ok {
		dir = parentFolder(v.c.Pane(v.c.Focused()).Dir)
	}
	if dir == "" {
		dir = "~"
	}
	f.dir = field(dir)
}

// parentFolder is the folder around dir, which is a path of any system, "" if there is none.
func parentFolder(dir string) string {
	i := strings.LastIndexAny(strings.TrimRight(dir, `/\`), `/\`)
	switch {
	case i < 0:
		return ""
	case i == 0 || dir[i-1] == ':':
		return dir[:i+1]
	}
	return dir[:i]
}

// follow lets the name follow the address.
func (f *cloneForm) follow() {
	if !f.named {
		from, _ := git.ParseSource(f.address.String())
		f.name = field(from.Name)
	}
}

func (f *cloneForm) say(m *Model, level look.Level, note string) {
	f.level, f.note = level, note
	m.relayout()
}

// check is the source of what was typed, or why it cannot be cloned.
func (f *cloneForm) check(m *Model) (git.Source, string) {
	from, err := git.ParseSource(f.address.String())
	name := strings.TrimSpace(f.name.String())
	switch {
	case err != nil:
		if typed := strings.TrimSpace(f.address.String()); secretInfo.MatchString(typed) {
			f.address = field(secretInfo.ReplaceAllString(typed, "$1"))
			return from, "Leave out the password, Crew keeps none and Git uses its own login."
		}
		if errors.Is(err, git.ErrSource) {
			return from, "Use https://, ssh:// or user@host:path."
		}
		return from, err.Error()
	case strings.TrimSpace(f.dir.String()) == "":
		return from, "Name the folder the new one goes into."
	case name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") || strings.HasPrefix(name, "-"):
		return from, "The name is one folder."
	case !f.can(m, f.machine):
		return from, "Choose a machine that can clone."
	}
	return from, ""
}

func (f *cloneForm) submit(m *Model) {
	if f.busy {
		return
	}
	from, refused := f.check(m)
	v, ok := m.viewOf(f.machine)
	if refused != "" || !ok {
		f.say(m, look.LevelWarning, refused)
		return
	}
	f.busy = true
	f.say(m, look.LevelHint, "Starting...")
	req := api.GitClone{Address: from.URL, Dir: strings.TrimSpace(f.dir.String()), Name: strings.TrimSpace(f.name.String())}
	v.c.Call(api.MethodGitClone, req, decoded(func(res api.GitStarted, err error) {
		f.busy = false
		if err != nil {
			f.say(m, look.LevelWarning, "Not possible: "+why(err))
			if m.pop != f {
				m.hintRefused("Not possible: " + why(err))
			}
			return
		}
		if f.job != nil {
			m.dropClone(f.job)
			f.job = nil
		}
		j := &cloneJob{form: f, c: v.c, id: res.Job, name: req.Name}
		m.clones = append(m.clones, j)
		f.note, f.output = "", nil
		if m.pop == f {
			m.closePopup()
		}
		m.relayout()
		m.followClone(j, 0)
	}))
}

// discard closes the window and forgets a failed clone.
func (f *cloneForm) discard(m *Model) {
	if f.job != nil {
		m.dropClone(f.job)
	}
	m.closePopup()
}

// terminal opens a terminal on the machine to set up the login there. The status line keeps the way back.
func (f *cloneForm) terminal(m *Model) {
	m.closePopup()
	m.onMachine(f.machine, destination{}, func(m *Model) {
		m.closeFiles()
		if len(m.client.Spaces()) == 0 {
			m.client.Act(api.MethodSpaceCreate, api.SpaceCreate{Focus: true})
			return
		}
		m.client.Act(api.MethodTabCreate, api.TabCreate{Focus: true})
	})
}

func (f *cloneForm) again(m *Model) {
	f.login, f.note = false, ""
	m.relayout()
}

func (f *cloneForm) gone(*Model) bool { return false }

// input is the field that has the keyboard, nil for the machines.
func (f *cloneForm) input() *renaming {
	switch f.focus {
	case cloneAddress:
		return &f.address
	case cloneDir:
		return &f.dir
	case cloneName:
		return &f.name
	}
	return nil
}

// change edits the field that has the keyboard.
func (f *cloneForm) change(m *Model, edit func(*renaming)) {
	in := f.input()
	if in == nil || f.busy || f.login {
		return
	}
	before := in.String()
	edit(in)
	if in.String() == before {
		m.relayout()
		return
	}
	f.note = ""
	switch f.focus {
	case cloneAddress:
		f.follow()
	case cloneDir:
		f.placed = true
	case cloneName:
		f.named = true
	}
	m.relayout()
}

func (f *cloneForm) paste(m *Model, text string) {
	f.change(m, func(r *renaming) { r.Insert(text) })
}

func (f *cloneForm) choose(m *Model, machine string) {
	v, ok := m.viewOf(machine)
	switch {
	case !ok || f.busy:
	case !f.can(m, machine):
		m.tellOutdated(v.ID, "Cloning a repository")
	default:
		f.machine, f.note = machine, ""
		f.suggest(m)
		m.relayout()
	}
}

// step chooses the next machine that can clone, or the one before.
func (f *cloneForm) step(m *Model, by int) {
	var able []string
	at := 0
	for _, v := range m.cloneViews() {
		if f.can(m, v.ID) {
			if v.ID == f.machine {
				at = len(able)
			}
			able = append(able, v.ID)
		}
	}
	if len(able) > 0 {
		f.choose(m, able[(at+by+len(able))%len(able)])
	}
}

func (f *cloneForm) key(m *Model, k tea.Key) {
	switch {
	case k.Code == tea.KeyEscape:
		f.discard(m)
	case f.busy:
	case k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter:
		if f.login {
			f.again(m)
			return
		}
		f.submit(m)
	case f.login:
	case k.Code == tea.KeyTab:
		by := 1
		if k.Mod&tea.ModShift != 0 {
			by = cloneFields - 1
		}
		f.focus = (f.focus + by) % cloneFields
		m.relayout()
	case f.focus == cloneMachine && k.Code == tea.KeyLeft:
		f.step(m, -1)
	case f.focus == cloneMachine && (k.Code == tea.KeyRight || k.Code == tea.KeySpace):
		f.step(m, 1)
	default:
		f.change(m, func(r *renaming) { r.edit(m, k) })
	}
}

func (f *cloneForm) gesture(m *Model, t target, g Gesture) {
	switch {
	case t.kind == onItem && f.inField(m, t.row, g):
		m.relayout()
	case g.Kind != Click:
	case t.kind == onOutside:
		f.discard(m)
	case g.Button == Left && t.kind == onItem:
		f.click(m, t.row)
	}
}

// inField gives a gesture to the field it is in, which gets the keyboard, and reports whether it was one for a field.
func (f *cloneForm) inField(m *Model, row int, g Gesture) bool {
	if row != cloneAddress && row != cloneDir && row != cloneName || f.busy || f.login {
		return false
	}
	before := f.focus
	f.focus = row
	if !m.fieldGesture(f.input(), g) {
		f.focus = before
		return false
	}
	return true
}

func (f *cloneForm) click(m *Model, row int) {
	switch {
	case row >= cloneMachines:
		if list := m.cloneViews(); row-cloneMachines < len(list) {
			f.focus = cloneMachine
			f.choose(m, list[row-cloneMachines].ID)
		}
	case row == cloneGo:
		f.submit(m)
	case row == cloneCancel:
		f.discard(m)
	case row == cloneTerminal:
		f.terminal(m)
	case row == cloneAgain:
		f.again(m)
	}
}

// OpenSpace implements Host.
func (h areaHost) OpenSpace(dir string) {
	if h.gone() {
		return
	}
	h.ToTerminal()
	h.m.client.Act(api.MethodSpaceCreate,
		api.SpaceCreate{Name: client.SpaceName(dir), AutoName: true, Focus: true, Launch: api.Launch{Dir: dir}})
}

// CloneRepository implements Host.
func (h areaHost) CloneRepository() {
	if !h.gone() {
		h.m.cloneRepository()
	}
}
