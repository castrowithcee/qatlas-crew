package git

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// What the branches view does with branches and the remote.
const (
	actionSwitch = "switch"
	actionNew    = "new-branch"
	actionFetch  = "fetch"
	actionPull   = "pull"
	actionPush   = "push"
)

// newBranchMsg is the name typed for a new branch.
type newBranchMsg struct {
	view *branches
	name string
}

func (b *branches) gitAt() api.GitAt { return api.GitAt{Space: b.at.space, Repo: b.repo} }

// checkedOut is the local branch that is checked out, none in a detached state.
func (b *branches) checkedOut() (api.GitBranch, bool) {
	i := slices.IndexFunc(b.all.Branches, func(n api.GitBranch) bool { return n.Current && !n.Remote })
	if i < 0 {
		return api.GitBranch{}, false
	}
	return b.all.Branches[i], true
}

// against says where the checked out branch stands against its upstream.
func against(n api.GitBranch) string {
	switch {
	case n.Upstream == "":
		return n.Name + " follows no remote branch."
	case n.Gone:
		return n.Name + " followed " + n.Upstream + ", which is gone."
	}
	return n.Name + " and " + n.Upstream + ": " + strconv.Itoa(n.Ahead) + " ahead, " + strconv.Itoa(n.Behind) + " behind."
}

// buttons offer what is done with the selected branch and the remote.
func (b *branches) buttons() []look.Button {
	out := []look.Button{{ID: buttonLog, Label: "Show history"}}
	if b.sel < len(b.all.Branches) && !b.all.Branches[b.sel].Current {
		out = append(out, look.Button{ID: actionSwitch, Label: "Switch"})
	}
	out = append(out, look.Button{ID: actionNew, Label: "New branch"}, look.Button{ID: actionFetch, Label: "Fetch"})
	if n, ok := b.checkedOut(); ok {
		pull, push := "Pull", "Push"
		if n.Behind > 0 {
			pull += " ↓" + strconv.Itoa(n.Behind)
		}
		if n.Ahead > 0 {
			push += " ↑" + strconv.Itoa(n.Ahead)
		}
		out = append(out, look.Button{ID: actionPull, Label: pull}, look.Button{ID: actionPush, Label: push})
	}
	return append(out, look.Button{ID: buttonActions, Label: "Actions"})
}

// do runs what changes a branch or talks to the remote, and reports whether id is such a thing.
func (b *branches) do(id string) bool {
	switch id {
	case actionSwitch:
		if b.sel < len(b.all.Branches) && !b.all.Branches[b.sel].Current {
			n := b.all.Branches[b.sel]
			b.a.act(b.at, "Switch branch", api.MethodGitBranchSwitch,
				api.GitBranchSwitch{GitAt: b.gitAt(), Name: n.Name, Remote: n.Remote})
		}
	case actionNew:
		b.a.host.Ask(ui.Question{
			Title: "New branch", Lines: []string{"It starts at the commit that is checked out."},
			Choices: []ui.Choice{{Label: "Create"}, {Label: "Cancel"}},
			Named:   func(name string) tea.Msg { return newBranchMsg{b, name} },
		})
	case actionFetch:
		b.a.sync(b.at, "Fetch", api.MethodGitFetch, b.gitAt())
	case actionPull, actionPush:
		b.withBranch(id)
	default:
		return false
	}
	return true
}

func (b *branches) withBranch(id string) {
	n, ok := b.checkedOut()
	if !ok {
		return
	}
	title, method := "Pull", api.MethodGitPull
	if id == actionPush {
		title, method = "Push", api.MethodGitPush
	}
	b.a.sync(b.at, title, method, api.GitSync{GitAt: b.gitAt(), Branch: n.Name})
}

func (b *branches) create(name string) {
	if name != "" {
		b.a.act(b.at, "New branch", api.MethodGitBranchCreate, api.GitBranchCreate{GitAt: b.gitAt(), Name: name})
	}
}
