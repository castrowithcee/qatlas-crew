package ui

import (
	"context"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	kit "github.com/castrowithcee/qatlas-kit/favorites"
	"github.com/castrowithcee/qatlas-kit/tui/icons"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/favorites"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// favoritesEvery is how often the file is looked at while a list of files shows.
	favoritesEvery = 2 * time.Second
	// favoritesTimeout bounds a look or a change, with what ssh is asked for it.
	favoritesTimeout = 20 * time.Second
)

// Favorites says where the shared list of favorites is.
type Favorites struct {
	File    string // "" for no favorites
	Resolve favorites.Resolve
	// Far is the machine of the only server, if that is not this one.
	Far favorites.Machine
	// After replaces the timer of the looks at the file, nil for that of the model.
	After func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
}

// EntryMarker is an area that can mark an entry of the folder it was told to show, by its path below the root.
type EntryMarker interface{ MarkEntry(path string) }

type favoritesState struct {
	book     *favorites.Book
	entries  []favorites.Entry
	failed   string
	seen     string // the stamp and the machines of what was read
	watching bool
	homes    map[*client.Client]string // of the users of the machines
}

type (
	// favoritesRead is what a look at the file found, or a change did.
	favoritesRead struct {
		seen    string
		fresh   bool // the entries were read
		entries []favorites.Entry
		failed  error
		refused error // a change that was not made
		polls   bool  // the next look follows
	}
	favoritesDue struct{}
)

func (m *Model) favoriteBook() *favorites.Book {
	if m.favorite.book == nil {
		m.favorite.book = favorites.New(m.side.Favorites.File, m.side.Favorites.Resolve)
	}
	return m.favorite.book
}

// favoriteMachines are the machines a favorite can be on.
func (m *Model) favoriteMachines() []favorites.Machine {
	if m.machine.all == nil {
		far := m.side.Favorites.Far
		return []favorites.Machine{{Target: far.Target, Config: far.Config}}
	}
	out := []favorites.Machine{{}}
	for _, one := range m.machine.all.Saved() {
		out = append(out, favorites.Machine{ID: one.ID, Target: one.Target, Config: one.SSHConfig})
	}
	return out
}

// filesShow reports that a list of files is on the screen.
func (m *Model) filesShow() bool {
	return m.inFiles() || slices.ContainsFunc(m.areas.tabs, func(a *areaTab) bool { return a.told && a.Kind == state.KindFiles })
}

// followFavorites looks at the file while a list of files shows, and asks for the home folder its paths start at.
func (m *Model) followFavorites() {
	if m.side.Favorites.File == "" || !m.filesShow() {
		return
	}
	// Once by itself for a connection, a click asks again where that failed.
	if v := m.facingView(); v.c != nil && v.State == machines.Connected {
		if _, asked := m.favorite.homes[v.c]; !asked {
			m.withHome(v.c, func(string) {})
		}
	}
	if !m.favorite.watching {
		m.favorite.watching = true
		m.later = append(m.later, m.readFavorites(nil, true))
	}
}

// readFavorites does change, if any, and then reads the file, if it or the machines are not as last seen.
func (m *Model) readFavorites(change func(context.Context, *favorites.Book) error, polls bool) tea.Cmd {
	book, machines, seen := m.favoriteBook(), m.favoriteMachines(), m.favorite.seen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), favoritesTimeout)
		defer cancel()
		out := favoritesRead{polls: polls}
		if change != nil {
			out.refused, seen = change(ctx, book), ""
		}
		out.seen = book.Stamp()
		for _, one := range machines {
			out.seen += "\x00" + one.ID + " " + one.Target + " " + one.Config
		}
		if out.seen != seen {
			out.fresh = true
			out.entries, out.failed = book.Read(ctx, machines)
		}
		return out
	}
}

func (r favoritesRead) fire(m *Model) {
	f := &m.favorite
	if r.refused != nil {
		m.hintRefused("Not saved: " + clean(r.refused.Error(), false))
	}
	if r.fresh {
		f.seen, f.entries, f.failed = r.seen, r.entries, ""
		if r.failed != nil {
			f.failed = clean(r.failed.Error(), false)
		}
		m.relayout()
	}
	if r.polls {
		after := m.after
		if m.side.Favorites.After != nil {
			after = m.side.Favorites.After
		}
		m.later = append(m.later, after(favoritesEvery, func(time.Time) tea.Msg { return favoritesDue{} }))
	}
}

func (favoritesDue) fire(m *Model) {
	if !m.filesShow() {
		m.favorite.watching = false
		return
	}
	m.later = append(m.later, m.readFavorites(nil, true))
}

// withHome gives do the home folder on the machine of c, which is asked for once, or "" if it is not to be had.
func (m *Model) withHome(c *client.Client, do func(home string)) {
	if home := m.favorite.homes[c]; home != "" {
		do(home)
		return
	}
	if m.favorite.homes == nil {
		m.favorite.homes = map[*client.Client]string{}
	}
	m.favorite.homes[c] = "" // asked
	c.Call(api.MethodDirList, api.DirList{}, decoded(func(res api.Dirs, err error) {
		if err != nil || res.Path == "" {
			do("") // a full path needs no home
			return
		}
		m.favorite.homes[c] = favorites.Slashed(res.Path)
		do(m.favorite.homes[c])
		m.relayout()
	}))
}

// FavoriteChoices implements Host.
func (h areaHost) FavoriteChoices(at api.FilesAt, folder bool) []Choice {
	m := h.m
	if m.side.Favorites.File == "" || at.Root == "" || h.gone() {
		return nil
	}
	v, full := h.view(), favorites.Slashed(folderOf(at))
	home := m.favorite.homes[v.c]
	machines := m.favoriteMachines()
	i := slices.IndexFunc(machines, func(one favorites.Machine) bool { return one.ID == v.ID })
	if i < 0 {
		return nil
	}
	if slices.ContainsFunc(m.favorite.entries, func(e favorites.Entry) bool { return e.Is(v.ID, home, full) }) {
		return []Choice{{Label: "Remove from favorites", Msg: frameChoice(func(m *Model) {
			m.withHome(v.c, func(home string) {
				m.later = append(m.later, m.readFavorites(func(ctx context.Context, b *favorites.Book) error {
					return b.Remove(ctx, machines, v.ID, home, full)
				}, false))
			})
		})}}
	}
	kind := kit.SingleFile
	if folder {
		kind = kit.Folder
	}
	return []Choice{{Label: "Add to favorites", Msg: frameChoice(func(m *Model) {
		m.withHome(v.c, func(home string) {
			m.later = append(m.later, m.readFavorites(func(ctx context.Context, b *favorites.Book) error {
				return b.Add(ctx, machines, machines[i], home, full, kind)
			}, false))
		})
	})}}
}

// favoriteRows are those of the sidebar of the Files window.
func (m *Model) favoriteRows(strip bool) []filesRow {
	a := m.files.front()
	if a == nil || m.side.Favorites.File == "" {
		return nil
	}
	if m.favorite.failed != "" {
		return []filesRow{{id: "favorites", label: "Cannot read the file", icon: icons.Star, tip: m.favorite.failed,
			open: func(m *Model) { m.hintRefused(m.favorite.failed) }}}
	}
	if len(m.favorite.entries) == 0 {
		if strip {
			return nil
		}
		return []filesRow{{label: "Right-click to add one.", quiet: true}}
	}
	rows := make([]filesRow, 0, len(m.favorite.entries))
	for i, e := range m.favorite.entries {
		rows = append(rows, m.favoriteRow(a, i, e))
	}
	return rows
}

func (m *Model) favoriteRow(a *areaTab, i int, e favorites.Entry) filesRow {
	title, where := clean(e.Title(), false), clean(e.Path, false)
	row := filesRow{id: "favorite:" + strconv.Itoa(i), label: title, icon: icons.Star, tip: where}
	host := clean(e.Host, false)
	if host == "" {
		host = "this device"
	}
	if !e.Known {
		row.dim, row.tail, row.tip = true, span{host, look.Current().Quiet}, where+" on "+host+", a machine qcrew does not know"
		row.open = func(m *Model) { m.addFavoriteMachine(e.Host) }
		return row
	}
	v, ok := m.viewOf(e.Machine)
	if !ok {
		row.dim, row.tail, row.tip = true, span{host, look.Current().Quiet}, where+" on "+host+", which is switched off"
		row.open = func(m *Model) { m.hintRefused("That machine is switched off") }
		return row
	}
	row.open = func(m *Model) { m.openFavorite(e) }
	if e.Machine != a.files.home.id {
		row.tail, row.tip = span{m.placeName(v), look.Current().Quiet}, where+" on "+m.placeName(v)
	} else if e.Kind == kit.Folder {
		now := favorites.Slashed(folderOf(a.Area.(FolderShower).Folder()))
		row.on = now != "" && e.Full(m.favorite.homes[a.files.client]) == now
	}
	return row
}

// openFavorite shows a folder, or the folder of a file with the file marked.
func (m *Model) openFavorite(e favorites.Entry) {
	folder, name := e.Path, ""
	if e.Kind == kit.SingleFile {
		folder, name = path.Dir(e.Path), path.Base(e.Path)
	}
	// A path relative to the home stays one, which the window then looks up below the home folder.
	at := filesPlace{Machine: e.Machine, FilesAt: api.FilesAt{Root: favorites.Native(folder)}}
	if !strings.HasPrefix(folder, "/") {
		rest := strings.TrimPrefix(strings.TrimPrefix(folder, "~"), "/")
		if rest == "." {
			rest = ""
		}
		at.FilesAt = api.FilesAt{Path: rest}
	}
	m.openFilesPlace(at)
	a := m.files.front()
	if marker, ok := a.Area.(EntryMarker); ok && name != "" && a.files.home.id == e.Machine {
		marker.MarkEntry(path.Join(at.Path, name))
	}
}

// addFavoriteMachine opens "Add machine" with the destination of a favorite filled in.
func (m *Model) addFavoriteMachine(host string) {
	if m.side.Setup == nil || m.machine.all == nil || host == "" || remote.CheckTarget(host) != nil {
		m.hintRefused("This machine cannot be added here")
		return
	}
	m.addMachine(nil)
	if list, ok := m.pop.(*searchList); ok && list.tabs != nil {
		list.tabs.pick(m, 1)
	}
	form, ok := m.pop.(*machineForm)
	if !ok {
		return
	}
	user, address, port := splitTarget(host)
	for i, value := range map[int]string{addAddress: address, addUser: user, addPort: port} {
		form.fields[i].Insert(clean(value, false))
	}
	m.relayout()
}

func splitTarget(target string) (user, address, port string) {
	if u, err := url.Parse(target); err == nil && u.Scheme == "ssh" && u.Hostname() != "" {
		if u.User != nil {
			user = u.User.Username()
		}
		return user, u.Hostname(), u.Port()
	}
	if at := strings.LastIndexByte(target, '@'); at >= 0 {
		user, target = target[:at], target[at+1:]
	}
	if host, p, ok := strings.Cut(target, ":"); ok && !strings.Contains(p, ":") {
		return user, host, p
	}
	return user, target, ""
}
