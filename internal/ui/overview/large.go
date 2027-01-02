package overview

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The orders of the large files.
const (
	byName = iota
	byLines
	bySize // characters of files, complexity of functions
	byChanges
)

// What can be clicked and done on the page of large files.
const (
	spotLargeList   = "large:copy"
	spotLargeAll    = "large:all"
	spotLargeLimits = "large:limits"
	spotLargeUpdate = "large:update"
	spotLargeView   = "large:view:" // followed by a view
	spotLargeSort   = "large:sort:" // followed by an order
)

// The views of the page of large files.
const (
	viewFiles = iota
	viewFunctions
	viewEvery // all of the kind that shows
)

// largeView is the page of large files of one repository.
type largeView struct {
	repo string
	pick bool // the repository of the folder is still to be found
	none bool // there is none
	view int
	fn   bool // functions rather than files
	by   int

	data   *api.OverviewLarge
	have   string // OverviewLargeRead.All of data
	err    string
	asking bool

	checked map[string]bool // by largeID
	cur     int             // of the rows
	curID   string
	top     int
}

// ShowLarge implements ui.LargeShower.
func (a *Area) ShowLarge(repo string) {
	a.at.typing = false
	a.at.large = &largeView{repo: repo, pick: repo == "", by: bySize, checked: map[string]bool{}}
}

func largeID(e api.OverviewLargeEntry) string { return e.Path + "\x00" + e.Function }

// all is what OverviewLargeRead.All has to ask for.
func (v *largeView) all() string {
	switch {
	case v.view != viewEvery:
		return ""
	case v.fn:
		return api.LargeAllFunctions
	}
	return api.LargeAllFiles
}

// usable reports that data holds what the view shows, also while it is asked for again.
func (v *largeView) usable() bool {
	kind := api.LargeAllFiles
	if v.fn {
		kind = api.LargeAllFunctions
	}
	return v.data != nil && (v.have == kind || v.have == "" && v.view != viewEvery)
}

// findRepo names the repository of the folder, which takes until the repositories are known.
func (v *largeView) findRepo(p *place) {
	if !v.pick || !p.known && p.err == "" {
		return
	}
	v.pick = false
	if repo, ok := p.single(); ok {
		v.repo = repo
		return
	}
	switch {
	case p.detail:
		v.repo = p.opened
	case len(p.repos) > 0 && !slices.Contains(p.repos, ""):
		v.none = true
	}
}

// fetchLarge asks for the page if it shows and what it has is not what the server has told of.
func (a *Area) fetchLarge() {
	p := a.at
	v := p.large
	if v == nil || !a.shown || !a.client.Can(proto.CapLargeFiles) {
		return
	}
	if v.findRepo(p); v.pick || v.none || v.asking || v.err != "" {
		return
	}
	if news, ok := a.client.Large(a.largeSpace(p), v.repo); ok && v.data != nil && v.have == v.all() &&
		news.Revision == v.data.Revision {
		return
	}
	at := a.largeSpace(p)
	want := v.all()
	v.asking = true
	a.client.AskLarge(api.OverviewLargeRead{GitAt: api.GitAt{Space: at, Repo: v.repo}, All: want},
		func(res api.OverviewLarge, err error) {
			v.asking = false
			if err != nil {
				v.err = look.Reason(err)
				return
			}
			v.data, v.have = &res, want
		})
}

// largeSpace names the folder in the requests for large files.
func (a *Area) largeSpace(p *place) state.ID { return a.client.FolderKeyOf(p.tab, p.space) }

// shown are the entries of the view in its order.
func (v *largeView) shown() (out []api.OverviewLargeEntry) {
	if !v.usable() || v.data.Off {
		return nil
	}
	for _, e := range v.data.Entries {
		if (e.Function != "") == v.fn && (v.view == viewEvery || len(e.Over) > 0) {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, v.compare)
	return out
}

func (v *largeView) compare(a, b api.OverviewLargeEntry) int {
	name := cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Function, b.Function))
	switch v.by {
	case byLines:
		return cmp.Or(cmp.Compare(b.Lines, a.Lines), name)
	case bySize:
		return cmp.Or(cmp.Compare(size(b), size(a)), name)
	case byChanges:
		return cmp.Or(cmp.Compare(b.Changes, a.Changes), name)
	}
	return name
}

func size(e api.OverviewLargeEntry) int {
	if e.Function != "" {
		return e.Complexity
	}
	return e.Chars
}

// picked are the checked entries of list, nil for none.
func (v *largeView) picked(list []api.OverviewLargeEntry) (out []api.OverviewLargeEntry) {
	for _, e := range list {
		if v.checked[largeID(e)] {
			out = append(out, e)
		}
	}
	return out
}

func (v *largeView) toggle(i int) {
	if list := v.shown(); i >= 0 && i < len(list) {
		id := largeID(list[i])
		v.checked[id] = !v.checked[id]
	}
}

func (v *largeView) checkAll() {
	list := v.shown()
	all := len(v.picked(list)) < len(list)
	for _, e := range list {
		v.checked[largeID(e)] = all
	}
}

// show switches the view. Its entries are others, so nothing stays checked.
func (v *largeView) show(view int) {
	switch view {
	case viewFiles, viewFunctions:
		v.fn = view == viewFunctions
		v.view = view
	default:
		v.view = viewEvery
	}
	if v.fn && v.by != byName {
		v.by = byLines
	}
	v.checked, v.cur, v.curID, v.top, v.err = map[string]bool{}, 0, "", 0, ""
}

// copyList is the text of the checked entries, or else of all that show, for a chat.
func (a *Area) copyList() {
	v := a.at.large
	list := v.shown()
	if picked := v.picked(list); picked != nil {
		list = picked
	}
	if len(list) == 0 {
		return
	}
	title := "Files "
	if v.fn {
		title = "Functions "
	}
	if v.view != viewEvery {
		title += "over the limit "
	}
	var b strings.Builder
	b.WriteString(title + "in " + printable(look.RepoName(a.at.root, v.repo)) + ":\n")
	for _, e := range list {
		b.WriteString(printable(e.Text) + "\n")
	}
	a.host.Copy(b.String())
}

// leaveLarge goes back to the repository.
func (a *Area) leaveLarge() {
	p := a.at
	v := p.large
	p.large, a.large = nil, false
	if _, single := p.single(); !single && slices.Contains(p.repos, v.repo) && !v.pick && !v.none {
		a.details(p, v.repo)
	}
}

// openLarge opens the file of row i, a function at its line.
func (a *Area) openLarge(i int) {
	v := a.at.large
	if list := v.shown(); i >= 0 && i < len(list) {
		a.host.OpenFile(api.FilesAt{Root: look.RepoFolder(a.at.root, v.repo), Path: list[i].Path},
			ui.FileSpot{Line: list[i].Line})
	}
}

// LargeShown implements ui.LargeSubject.
func (a *Area) LargeShown() (state.ID, string, bool) {
	if p := a.at; p != nil && p.large != nil && !p.large.pick && !p.large.none {
		return a.largeSpace(p), p.large.repo, true
	}
	return "", "", false
}

// largeMsg is an entry picked in the menu of a row.
type largeMsg struct {
	do     string
	e      api.OverviewLargeEntry
	reason string
}

func (a *Area) largeChoices(i int) []ui.Choice {
	list := a.at.large.shown()
	if i < 0 || i >= len(list) {
		return nil
	}
	e := list[i]
	out := []ui.Choice{
		{Label: "Open", Msg: largeMsg{do: "open", e: e}, Key: "enter", As: "Open entry"},
		{},
		{Label: "Copy this line", Msg: largeMsg{do: "line", e: e}},
		{Label: "Copy path", Msg: largeMsg{do: "path", e: e}},
	}
	if len(e.Over) > 0 {
		out = append(out, ui.Choice{}, ui.Choice{Label: "Allow this size…", Msg: largeMsg{do: "ask", e: e}})
	}
	return out
}

func (a *Area) largeDo(msg largeMsg) {
	v := a.at.large
	if v == nil {
		return
	}
	switch msg.do {
	case "open":
		a.openLarge(slices.IndexFunc(v.shown(), func(e api.OverviewLargeEntry) bool { return largeID(e) == largeID(msg.e) }))
	case "line":
		a.host.Copy(printable(msg.e.Text))
	case "path":
		a.host.CopyPath(msg.e.Path)
	case "ask":
		a.askAllow(msg.e)
	case "allow":
		a.allow(msg.e, msg.reason)
	}
}

// askAllow asks why a file or function may stay as large as it is.
func (a *Area) askAllow(e api.OverviewLargeEntry) {
	if !a.client.Can(proto.CapLargeLimits) {
		a.host.Outdated("Allowing a size")
		return
	}
	name := e.Path
	if e.Function != "" {
		name += ": " + e.Function
	}
	a.host.Ask(ui.Question{Title: "Allow this size?",
		Lines: []string{printable(name) + " may stay as large as it is now. It shows up again when it grows. Why is it fine?"},
		// The first choice takes what Named makes of the text.
		Choices: []ui.Choice{{Label: "Allow"}, {Label: "Cancel"}},
		Named:   func(reason string) tea.Msg { return largeMsg{do: "allow", e: e, reason: reason} },
	})
}

// allow has the server note the size in the shared limits. It tells of the new list by itself.
func (a *Area) allow(e api.OverviewLargeEntry, reason string) {
	v := a.at.large
	a.client.Call(api.MethodOverviewSetLimits, api.OverviewLimitsChange{
		GitAt: api.GitAt{Space: a.largeSpace(a.at), Repo: v.repo}, Change: api.LimitsAllow,
		Path: e.Path, Function: e.Function, Reason: reason,
	}, func(_ json.RawMessage, err error) {
		if err != nil {
			a.host.Ask(ui.Question{Title: "Not allowed", Lines: []string{look.Reason(err)},
				Choices: []ui.Choice{{Label: "OK"}}})
		}
	})
}

// largeActions are those above the page of large files.
func (a *Area) largeActions() []look.Action {
	if !a.client.Can(proto.CapLargeFiles) {
		return []look.Action{{ID: spotLargeUpdate, Key: "u", Label: "Update"}}
	}
	return []look.Action{{ID: spotLargeList, Key: "y", Label: "Copy list"}, {ID: spotLargeLimits, Key: "l", Label: "Limits"},
		{ID: spotRefresh, Key: "r", Label: "Refresh"}}
}

// pressLarge does what a button or title of the page of large files names, and reports whether it did.
func (a *Area) pressLarge(id string) bool {
	v := a.at.large
	if n, ok := strings.CutPrefix(id, spotLargeView); ok {
		v.show(int(n[0] - '0'))
		return true
	}
	if n, ok := strings.CutPrefix(id, spotLargeSort); ok {
		v.by, v.top = int(n[0]-'0'), 0
		return true
	}
	switch id {
	case spotBack:
		a.leaveLarge()
	case spotRefresh:
		v.data, v.err = nil, ""
	case spotLargeList:
		a.copyList()
	case spotLargeAll:
		v.checkAll()
	case spotLargeLimits:
		a.host.LargeLimits(a.largeSpace(a.at), v.repo)
	case spotLargeUpdate:
		a.host.Outdated("Listing large files")
	default:
		return false
	}
	return true
}

// largeKey takes the keys of the page that do not move the selection.
func (a *Area) largeKey(key string) {
	v := a.at.large
	switch key {
	case "esc", "backspace":
		a.leaveLarge()
	case "space":
		v.toggle(v.cur)
	case "ctrl+a":
		v.checkAll()
	case "v":
		v.show((v.view + 1) % (viewEvery + 1))
	case "s":
		orders := byChanges + 1
		if v.fn {
			orders = byChanges // functions have none
		}
		v.by = (v.by + 1) % orders
	case "m":
		a.menuOfRow()
	default:
		for _, action := range a.largeActions() {
			if action.Key == key {
				a.pressLarge(action.ID)
			}
		}
	}
}
