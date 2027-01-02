package ui

import (
	"cmp"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The section Large files shows the shared limits of the machine of the project, which only its server reads and writes.

// largeLimitsKey starts the key of a value that is typed in the section, followed by a rule or by limitsFolder.
const (
	largeLimitsKey = "large:"
	limitsFolder   = "folder"
	// limitsEvery is how often the open section reads the limits again, which other programs change too.
	limitsEvery = 2 * time.Second
)

// wholeNumber is digits, possibly with their thousands apart.
var wholeNumber = regexp.MustCompile(`^(\d+|\d{1,3}(,\d{3})+)$`)

type limitsDue struct{}

// LargeSubject is an area that shows the large files of a repository, which the settings are about then.
type LargeSubject interface {
	LargeShown() (space state.ID, repo string, ok bool)
}

// largeLimits is what the section keeps.
type largeLimits struct {
	chosen bool // at was named by who opened the settings
	only   bool // the values of the project and not those for all
	at     api.GitAt
	asked  bool
	data   *api.OverviewLimits
	err    string
	start  string // of the value that is typed
	// Only the answer to the latest request counts, so that a late one cannot bring back an older state.
	sent, changed, reading, changing int
}

var limitsSection int

func (m *Model) largeSubject() api.GitAt {
	if a := m.activeArea(); a != nil {
		if s, ok := a.Area.(LargeSubject); ok {
			if space, repo, ok := s.LargeShown(); ok {
				return api.GitAt{Space: space, Repo: repo}
			}
		}
	}
	c := m.client.Client
	at := c.FolderKey()
	repo, _ := c.FolderRepo(at)
	return api.GitAt{Space: at, Repo: repo.Repo}
}

// openLimits opens the section for the project of a repository.
func (m *Model) openLimits(space state.ID, repo string) {
	m.openSettingsAt(limitsSection)
	if p, ok := m.pop.(*settingsPage); ok {
		p.large = largeLimits{chosen: true, only: true, at: api.GitAt{Space: space, Repo: repo}}
	}
}

func (m *Model) loadLimits(p *settingsPage) {
	c := m.client.Client
	if c == nil || !c.Can(proto.CapLargeLimits) {
		return
	}
	if !p.large.chosen {
		p.large.at = m.largeSubject()
		// The repository of the folder may still be unknown.
		c.AskFolderRepo(c.FolderKey(), func() {
			if at := m.largeSubject(); !p.large.chosen && at != p.large.at {
				p.large.at = at
				m.readLimits(p)
			}
		})
	}
	m.readLimits(p)
}

func (m *Model) readLimits(p *settingsPage) {
	at := p.large.at
	p.large.asked = true
	p.large.sent++
	p.large.reading++
	n := p.large.sent
	request(m, api.MethodOverviewLimits, at, func(res api.OverviewLimits, err error) {
		p.large.reading--
		// While a value is typed nothing changes below it, a later read brings the new state.
		if at != p.large.at || n != p.large.sent || strings.HasPrefix(p.editing, largeLimitsKey) {
			return
		}
		p.large.err = ""
		if err != nil {
			p.large.err = clean(why(err), false)
		} else {
			p.large.data = &res
		}
		m.relayout()
	})
}

// followLimits loads the open section however it was opened, and from then on reads it again while it is open.
func (m *Model) followLimits() {
	p := m.limitsPage()
	if p == nil {
		return
	}
	if !p.large.asked {
		m.loadLimits(p)
	}
	if p.large.asked && !m.limitsWatching {
		m.limitsWatching = true
		m.awaitLimits()
	}
}

func (m *Model) limitsPage() *settingsPage {
	if p, ok := m.pop.(*settingsPage); ok && p.section == limitsSection {
		return p
	}
	return nil
}

func (m *Model) awaitLimits() {
	m.later = append(m.later, m.after(limitsEvery, func(time.Time) tea.Msg { return limitsDue{} }))
}

func (limitsDue) fire(m *Model) {
	p := m.limitsPage()
	if p == nil {
		m.limitsWatching = false
		return
	}
	if p.large.reading == 0 && p.large.changing == 0 && !strings.HasPrefix(p.editing, largeLimitsKey) {
		m.readLimits(p)
	}
	m.awaitLimits()
}

// onlyProject reports that the values of the project show.
func (l largeLimits) onlyProject() bool { return l.only && l.data != nil && l.data.Project != "" }

// changeLimits has the server make one change, which shows at once.
func (m *Model) changeLimits(p *settingsPage, change api.OverviewLimitsChange) {
	at := p.large.at
	change.GitAt = at
	change.Project = p.large.onlyProject()
	p.note = ""
	p.large.sent++
	p.large.changed = p.large.sent
	p.large.changing++
	n := p.large.changed
	request(m, api.MethodOverviewSetLimits, change, func(res api.OverviewLimits, err error) {
		p.large.changing--
		switch {
		case err != nil:
			p.say(look.LevelWarning, "", clean(why(err), false))
		case at == p.large.at && n == p.large.changed:
			p.large.sent++ // what was asked for before this answer is older
			p.large.data, p.large.err = &res, ""
			m.client.RetryLarge()
		}
		m.relayout()
	})
}

// commitLimit takes what was typed into a value or as a folder.
func (m *Model) commitLimit(p *settingsPage, what string) {
	typed := strings.TrimSpace(p.input.String())
	if typed == p.large.start {
		p.editing = ""
		return
	}
	if what == limitsFolder {
		p.editing = ""
		if typed != "" {
			m.changeLimits(p, api.OverviewLimitsChange{Change: api.LimitsSkipAdd, Folder: typed})
		}
		return
	}
	change := api.OverviewLimitsChange{Change: api.LimitsSet, Rules: []string{what}}
	// The server keeps a limit in 32 bits.
	n, err := strconv.ParseInt(strings.ReplaceAll(typed, ",", ""), 10, 32)
	switch {
	case typed == "" && p.large.onlyProject():
		change = api.OverviewLimitsChange{Change: api.LimitsReset, Rules: []string{what}}
	case typed == "" || err == nil && n == 0:
		change.Value = new(api.LimitOff)
	case err != nil || !wholeNumber.MatchString(typed):
		p.say(look.LevelWarning, p.editing, "Only a whole number")
		p.showNote(m)
		return
	default:
		change.Value = new(int(n))
	}
	p.editing = ""
	m.changeLimits(p, change)
}

func limitItems(m *Model, p *settingsPage) []settingsItem {
	l := &p.large
	if c := m.client.Client; c == nil || !c.Can(proto.CapLargeLimits) {
		return []settingsItem{{hint: "Limits need a newer version of qcrew.", controls: []settingsControl{{label: "Update",
			on: true, run: func(m *Model, _ *settingsPage) { m.tellOutdated(m.machine.now.ID, "Setting limits for large files") }}}}}
	}
	d := l.data
	if d == nil {
		return []settingsItem{{hint: cmp.Or(l.err, "Reading the limits...")}}
	}
	only := l.onlyProject()
	out := limitLevels(d, only)
	if l.err != "" {
		out = append(out, settingsItem{label: "The limits could not be read again", hint: l.err})
	}
	if d.Problem != "" {
		return append(out, settingsItem{label: "The limits cannot be changed", hint: clean(d.Problem, false)})
	}
	out = append(out, showItem(d, only), tellItem(m, d, only), settingsItem{label: "Limits", head: true})
	for _, row := range limitRows {
		out = append(out, row.item(m, p, d, only))
	}
	out = append(out, settingsItem{label: "Left out", head: true}, folderItem(p, d, only))
	if only {
		out = append(out, allowedItems(d)...)
	}
	return out
}

// limitLevels switches between the values for all projects and those of the project.
func limitLevels(d *api.OverviewLimits, only bool) []settingsItem {
	level := func(label string, project bool) settingsControl {
		return settingsControl{label: label, on: only == project,
			run: func(_ *Model, p *settingsPage) { p.large.only, p.note = project, "" }}
	}
	controls := []settingsControl{level("All projects", false)}
	if d.Project != "" {
		name := clean(path.Base(d.Project), false)
		controls = append(controls, level("Only "+name, true))
	}
	hint := "What counts where a project says nothing else. An empty field means no limit."
	if only {
		hint = "An empty field takes the value for all projects, which stands in it. 0 means no limit."
	}
	return []settingsItem{{controls: controls},
		{hint: hint + " Shared with Qatlas Files and Argus on the machine of the project, nothing is written into the project."}}
}

func showItem(d *api.OverviewLimits, only bool) settingsItem {
	it := settingsItem{label: "Show large files", hint: "A sign in the status line, in Files and in the overview"}
	it.controls = levelSwitch(only, d.Show, d.ProjectShow, func(on *bool) api.OverviewLimitsChange {
		return api.OverviewLimitsChange{Change: api.LimitsShow, Show: on}
	})
	return it
}

// tellItem offers the update where the server cannot tell an agent.
func tellItem(m *Model, d *api.OverviewLimits, only bool) settingsItem {
	it := settingsItem{label: "Tell the agent by itself", hint: "When an agent is done and a file in its folder went " +
		"over the limit, Crew sends it the list. Not while several agents work in that folder. Only with Claude Code and " +
		"Codex, whose input field Crew can read"}
	if !m.client.Client.Can(proto.CapLargeTell) {
		it.hint += ". Needs a newer version of qcrew."
		it.controls = []settingsControl{{label: "Update", on: true, run: func(m *Model, _ *settingsPage) {
			m.tellOutdated(m.machine.now.ID, "Telling an agent about large files")
		}}}
		return it
	}
	it.controls = levelSwitch(only, d.Tell, d.ProjectTell, func(on *bool) api.OverviewLimitsChange {
		return api.OverviewLimitsChange{Change: api.LimitsTell, Tell: on}
	})
	return it
}

// levelSwitch is a switch for all projects, and in a project also the choice to take the value for all.
func levelSwitch(only, forAll bool, set *bool, change func(*bool) api.OverviewLimitsChange) []settingsControl {
	run := func(on *bool) func(*Model, *settingsPage) {
		return func(m *Model, p *settingsPage) { m.changeLimits(p, change(on)) }
	}
	if !only {
		return []settingsControl{switchOf(forAll, run(new(!forAll)))}
	}
	all := "as all: off"
	if forAll {
		all = "as all: on"
	}
	return []settingsControl{
		{label: all, on: set == nil, run: run(nil)},
		{label: "on", on: set != nil && *set, run: run(new(true))},
		{label: "off", on: set != nil && !*set, run: run(new(false))},
	}
}

// unitWidths are the longest units of the two limits, so that the fields stand in columns.
var unitWidths = [2]int{len("lines"), len("characters")}

// limitRow is a line of the section with the two limits of one kind of file, or of functions.
type limitRow struct {
	label, hint  string
	rules, units [2]string
}

var limitRows = []limitRow{
	{"Source files", "Without tests", [2]string{"lines-code", "chars-code"}, [2]string{"lines", "characters"}},
	{"Tests", "", [2]string{"lines-test", "chars-test"}, [2]string{"lines", "characters"}},
	{"Markdown", "Its lines are often long, so characters count too",
		[2]string{"lines-markdown", "chars-markdown"}, [2]string{"lines", "characters"}},
	{"Other files", "Such as text and JSON", [2]string{"lines-other", "chars-other"}, [2]string{"lines", "characters"}},
	{"Functions", "Each one by itself. Branches say how hard it is to follow",
		[2]string{"func-lines", "func-complexity"}, [2]string{"lines", "branches"}},
}

// limitValue is what counts for a rule at the level that shows, and whether that level says so itself.
func limitValue(d *api.OverviewLimits, rule string, only bool) (value int, own bool) {
	for _, r := range d.Rules {
		if r.Rule != rule {
			continue
		}
		value = r.Default
		if r.All != nil {
			value, own = *r.All, !only
		}
		if only && r.Project != nil {
			value, own = *r.Project, true
		}
		return value, own
	}
	return api.LimitOff, false
}

func (row limitRow) item(m *Model, p *settingsPage, d *api.OverviewLimits, only bool) settingsItem {
	it := settingsItem{label: row.label, hint: row.hint}
	var reset []string
	for i, rule := range row.rules {
		value, own := limitValue(d, rule, only)
		text := "none"
		if value != api.LimitOff {
			text = strconv.Itoa(value)
		}
		// Where the project says nothing an empty field takes the value for all, so it starts empty.
		start := ""
		switch {
		case only && !own:
		case value != api.LimitOff:
			start = text
		case only:
			start = "0"
		}
		if own {
			reset = append(reset, rule)
		}
		key := largeLimitsKey + rule
		if p.editing == key {
			it.key, it.state = key, row.units[i]
		}
		it.controls = append(it.controls, settingsControl{label: text, unit: m.pad(row.units[i], unitWidths[i]), kind: valueControl,
			muted: only && !own, run: editLimit(key, start)})
	}
	if reset != nil {
		tip := "Back to the value Crew comes with"
		if only {
			tip = "Back to the value for all projects"
		}
		it.controls = append(it.controls, settingsControl{label: "Reset", tip: tip, run: func(m *Model, p *settingsPage) {
			m.changeLimits(p, api.OverviewLimitsChange{Change: api.LimitsReset, Rules: reset})
		}})
	}
	return it
}

func editLimit(key, start string) func(*Model, *settingsPage) {
	return func(m *Model, p *settingsPage) {
		p.large.start = start
		p.edit(m, key, start)
	}
}

func folderItem(p *settingsPage, d *api.OverviewLimits, only bool) settingsItem {
	folders := d.Skip
	it := settingsItem{label: "Folders", hint: "Code of others and generated files. What git ignores is left out anyway"}
	if only {
		folders = d.ProjectSkip
		it.hint = "In addition to the ones for all projects: " + clean(strings.Join(d.Skip, ", "), false)
	}
	for _, f := range folders {
		name := clean(f, false)
		it.controls = append(it.controls, settingsControl{label: name + " ×", tip: "Remove " + name,
			run: func(m *Model, p *settingsPage) {
				m.changeLimits(p, api.OverviewLimitsChange{Change: api.LimitsSkipRemove, Folder: f})
			}})
	}
	key := largeLimitsKey + limitsFolder
	if p.editing == key {
		it.key = key
	}
	it.controls = append(it.controls, settingsControl{label: "Add folder", run: editLimit(key, "")})
	return it
}

func allowedItems(d *api.OverviewLimits) []settingsItem {
	out := []settingsItem{{label: "Allowed sizes", head: true}}
	for _, a := range d.Allowed {
		name := clean(a.Path, false)
		if a.Function != "" {
			name += ": " + clean(a.Function, false)
		}
		var sizes []string
		for _, l := range a.Limits {
			unit := "lines"
			switch {
			case strings.HasPrefix(l.Rule, "chars-"):
				unit = "characters"
			case l.Rule == "func-complexity":
				unit = "branches"
			}
			if l.Value == api.LimitOff {
				sizes = append(sizes, "any number of "+unit)
			} else {
				sizes = append(sizes, look.Grouped(l.Value)+" "+unit)
			}
		}
		out = append(out, settingsItem{label: name,
			hint: "up to " + strings.Join(sizes, ", ") + ". " + clean(a.Reason, false),
			controls: []settingsControl{{label: "Remove", run: func(m *Model, p *settingsPage) {
				m.changeLimits(p, api.OverviewLimitsChange{Change: api.LimitsDisallow, Path: a.Path, Function: a.Function})
			}}}})
	}
	if len(out) == 1 {
		out = append(out, settingsItem{hint: "None. Right-click a file in the list to allow its size."})
	}
	return out
}
