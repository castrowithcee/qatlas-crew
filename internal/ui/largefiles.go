package ui

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-kit/tui/icons"

	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// LargeShower is an area that can show what is over its limits in a repository.
type LargeShower interface {
	Area
	// ShowLarge takes a repository as git.repos names it, "" for that of the folder.
	ShowLarge(repo string)
}

const largeName = "Large files"

// openLargeFiles opens the overview with the large files of repo, and offers the update where the server cannot list
// them.
func (m *Model) openLargeFiles(repo string) {
	m.openView(state.KindOverview, func(a Area) {
		if s, ok := a.(LargeShower); ok {
			s.ShowLarge(repo)
		}
	})
	if !m.client.Can(proto.CapLargeFiles) {
		m.tellOutdated(m.machine.now.ID, "Listing large files")
	}
}

func (m *Model) largeCommands() []command {
	if !slices.Contains(m.offered(), state.KindOverview) {
		return nil
	}
	return []command{{id: "open:large", name: largeName, desc: "Files and functions over their limits in this project",
		icon: look.ActionIcon(largeName), run: func(m *Model) { m.openLargeFiles("") }}}
}

// askLarge keeps the numbers of the repository of the active tab current, for the sign in the status line.
func (m *Model) askLarge() {
	c := m.client.Client
	if c == nil || !m.hasStatusLine() {
		return
	}
	at := c.FolderKey()
	if !inRepo(c) {
		return // without git there is no repository to measure for the sign
	}
	c.AskFolderRepo(at, nil)
	if repo, ok := c.FolderRepo(at); ok {
		c.WantLarge(at, repo.Repo, false, nil)
	}
}

// inRepo reports that git has told of a repository around the folder of the active tab or the focused pane.
func inRepo(c *client.Client) bool {
	if sp, _ := c.Tab(); sp != nil {
		if _, ok := c.Git(sp.ID); ok {
			return true
		}
	}
	at, ok := c.PaneGit()
	return ok && at.Git != nil
}

// largeNews is the repository of the active tab and how much of it is over the limits, none while that is not known.
func (m *Model) largeNews() (repo client.FolderRepo, count int) {
	c := m.client.Client
	at := c.FolderKey()
	repo, ok := c.FolderRepo(at)
	if !ok || !c.Can(proto.CapLargeFiles) {
		return repo, 0
	}
	if news, ok := c.Large(at, repo.Repo); ok && !news.Off {
		count = news.Files + news.Functions
	}
	return repo, count
}

// statusLarge is the sign with the number of what is over its limit.
func (m *Model) statusLarge() statusPart {
	if m.inFiles() {
		return statusPart{}
	}
	_, n := m.largeNews()
	if n == 0 {
		return statusPart{}
	}
	sign := cmp.Or(m.iconStyles().Icon(icons.Warning), "▲")
	out := statusPart{action: statusLargeFiles, spans: []span{{" " + sign + " " + strconv.Itoa(n) + " ", changedStyle()}}}
	out.at = Rect{Width: m.spansWidth(out.spans), Height: 1}
	return out
}

// largeTip says what the sign in the status line stands for.
func (m *Model) largeTip() string {
	repo, n := m.largeNews()
	return strconv.Itoa(n) + " over their limit in " + clean(look.RepoName(repo.Folder, repo.Repo), false)
}
