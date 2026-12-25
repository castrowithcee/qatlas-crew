package overview

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

var sample = []struct {
	repo, branch           string
	changes, ahead, behind int
	lines                  int
}{
	{"shop-api", "main", 4, 1, 0, 42300},
	{"docs-site", "main", 0, 0, 0, 18900},
	{"clients/bakery-web", "main", 0, 0, 0, 15200},
	{"clients/garden-shop", "feat/checkout", 7, 2, 0, 28700},
	{"clients/dentist-forms", "main", 0, 0, 4, 9400},
	{"clients/museum-guide", "main", 1, 0, 0, 22800},
	{"clients/choir-calendar", "main", 0, 0, 0, 6100},
	{"infra/backup-job", "fix/disk-full", 2, 0, 2, 3100},
	{"infra/dns-zones", "main", 0, 0, 0, 1200},
	{"infra/server-setup", "main", 0, 3, 0, 7600},
	{"tools/imgsize", "main", 0, 0, 0, 900},
	{"tools/logcut", "main", 0, 0, 0, 2700},
	{"tools/mailcheck", "main", 3, 0, 0, 5200},
	{"tools/timer", "next", 0, 0, 0, 1800},
	{"tools/漢字-repo", "main", 0, 0, 0, 100},
}

// many is a space with n repositories.
func many(n int) *fake {
	d := &fake{byName: map[string]api.OverviewRepo{}, code: map[string]api.OverviewCode{}}
	for i := range n {
		s := sample[i%len(sample)]
		repo := s.repo
		if i >= len(sample) {
			repo = fmt.Sprintf("%s-%d", repo, i/len(sample))
		}
		d.repos = append(d.repos, repo)
		d.byName[repo] = api.OverviewRepo{Path: "/work/demo/" + repo, Commits: 9, Branches: 1,
			Tree: api.OverviewTree{Branch: s.branch, Upstream: "origin/" + s.branch,
				Changes: s.changes, Ahead: s.ahead, Behind: s.behind},
			Recent: []api.GitCommit{{ID: "abc1234", Subject: "Change", When: now.AddDate(0, 0, -(i%20 + 1)).UnixMilli()}}}
		d.code[repo] = api.OverviewCode{Commit: "abc1234", Lines: s.lines, Languages: []api.OverviewLanguage{
			{Name: "Go", Lines: s.lines * 3 / 4}, {Name: "Shell", Lines: s.lines - s.lines*3/4}}}
	}
	return d
}

// load shows the overview and waits until everything about every repository is there.
func (f *fixture) load() {
	f.t.Helper()
	f.open()
	f.wait("all repositories", func() bool {
		p := f.area.at
		if !p.known || f.area.running > 0 || f.area.counting || len(p.queue) > 0 {
			return false
		}
		for _, r := range p.rows {
			if r.head() != "" && r.codeFor == "" {
				return false
			}
		}
		return true
	})
}

func (f *fixture) press(keys ...string) {
	for _, k := range keys {
		switch k {
		case "enter":
			f.send(tea.KeyPressMsg{Code: tea.KeyEnter})
		case "esc":
			f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
		case "down":
			f.send(tea.KeyPressMsg{Code: tea.KeyDown})
		case "home":
			f.send(tea.KeyPressMsg{Code: tea.KeyHome})
		case "backspace":
			f.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
		default:
			f.send(tea.KeyPressMsg{Code: []rune(k)[0], Text: k})
		}
	}
	f.sync()
}

func (f *fixture) has(want ...string) {
	f.t.Helper()
	for _, w := range want {
		if !f.shows(w) {
			f.t.Errorf("no %q\n%s", w, strings.Join(f.screen(), "\n"))
		}
	}
}

func (f *fixture) hasNot(unwanted ...string) {
	f.t.Helper()
	for _, w := range unwanted {
		if f.shows(w) {
			f.t.Errorf("%q shows\n%s", w, strings.Join(f.screen(), "\n"))
		}
	}
}

func TestListScreens(t *testing.T) {
	for _, width := range []int{40, 100, 160} {
		f := start(t, width, 34, many(15))
		agent(f)
		if width == 40 {
			f.click("Switch")
		}
		f.load()
		f.snapshot(fmt.Sprintf("list%d", width))
		f.click("Cards")
		f.snapshot(fmt.Sprintf("cards%d", width))
	}
}

func TestListOfNoRepository(t *testing.T) {
	f := start(t, 100, 30, &fake{})
	f.open()
	f.has("No repository here.", "all 0", "to pull 0")
}

func TestFilterAndQuickSelectionWorkTogether(t *testing.T) {
	d := many(15)
	d.repos = append(d.repos, "broken")
	f := start(t, 160, 40, d)
	agent(f)
	f.load()
	f.has("all 16", "changed 5", "to push 3", "to pull 2", "Could not read: not a repository", "claude working")

	f.press("/", "c", "l", "i", "e", "n", "t", "s", "v", "s")
	if f.area.at.query.String() != "clientsvs" {
		t.Fatalf("keys of the list acted while typing: %q", f.area.at.query.String())
	}
	f.press("backspace", "backspace")
	f.has("garden-shop", "bakery-web", "all 16")
	f.hasNot("shop-api", "claude working")
	f.press("enter", "c") // changed
	f.has("garden-shop", "museum-guide")
	f.hasNot("bakery-web", "backup-job")
	f.click("to pull 2")
	f.has("dentist-forms")
	f.hasNot("garden-shop")
	f.click("all 16")
	f.click("Clear filter")
	f.press("/", "c", "h", "e", "c", "k", "o", "u", "t") // a branch
	f.has("garden-shop")
	f.hasNot("shop-api")
	f.press("esc")
	f.click("Clear filter")
	f.press("/", "z", "z", "z")
	f.has("No repository matches.")
	f.press("esc")
	if f.area.at.typing || !f.area.shown {
		t.Fatal("esc did not only end the typing")
	}
	f.press("esc")
	if f.area.shown {
		t.Error("esc did not leave the area")
	}
}

func TestSortByTitle(t *testing.T) {
	f := start(t, 160, 40, many(15))
	f.load()
	above := func(first, second string) {
		t.Helper()
		a, b := -1, -1
		for y, line := range f.screen() {
			if strings.Contains(line, first) {
				a = y
			}
			if strings.Contains(line, second) {
				b = y
			}
		}
		if a < 0 || b < 0 || a > b {
			t.Errorf("%s is not above %s\n%s", first, second, strings.Join(f.screen(), "\n"))
		}
	}
	above("docs-site", "shop-api")
	f.click("Changes")
	above("garden-shop", "shop-api")
	f.click("Lines")
	above("shop-api", "garden-shop")
	f.has("Lines▾", "clients/garden-shop")
	f.click("Name")
	above("docs-site", "shop-api")
}

func TestBackKeepsFilterSortAndPlace(t *testing.T) {
	f := start(t, 100, 20, many(200))
	f.load()
	f.press("/", "m", "a", "i", "n", "enter", "s", "s")
	for range 30 {
		f.press("down")
	}
	before := strings.Join(f.screen(), "\n")
	f.press("enter")
	f.has("‹ Overview", "Branch")
	f.press("esc")
	if after := strings.Join(f.screen(), "\n"); after != before {
		t.Errorf("not the same place\n%s\n%s", before, after)
	}
	f.press("enter")
	f.click("‹ Overview")
	if after := strings.Join(f.screen(), "\n"); after != before {
		t.Errorf("not the same place by click\n%s", after)
	}
}

func TestScrollbarOfTheListDrags(t *testing.T) {
	f := start(t, 100, 20, many(200))
	f.load()
	f.has("▐")
	side := 100 - f.area.width
	y := f.area.bodyY + 1
	x := side + f.area.width - 1
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y},
		tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y + 8},
		tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y + 8})
	if f.area.at.top == 0 || f.area.paged {
		t.Errorf("dragging did not scroll: %d", f.area.at.top)
	}
}

func TestMenuOfARepository(t *testing.T) {
	f := start(t, 100, 30, many(15))
	f.load()
	f.press("m")
	f.has("Details", "Open as space")
	f.click("Details")
	f.sync()
	f.has("‹ Overview")
}

func TestWorktreesShowOnceBelowTheirRepository(t *testing.T) {
	f := start(t, 160, 30, demo())
	f.open()
	f.has("all 3", "└ worktree tree", "└ worktree far")
	f.click("worktree tree")
	f.sync()
	f.has("(worktree)", "‹ Overview")
}

func TestViewIsRemembered(t *testing.T) {
	file := filepath.Join(t.TempDir(), "client.json")
	side, err := ui.LoadSidebar(file)
	if err != nil {
		t.Fatal(err)
	}
	side.SetCardsView(true)
	if side, err = ui.LoadSidebar(file); err != nil || !side.CardsView() {
		t.Errorf("not remembered: %v %v", side.CardsView(), err)
	}
}

// BenchmarkTypingInTheFilter measures a key and the screen after it with 200 repositories.
func BenchmarkTypingInTheFilter(b *testing.B) {
	for _, cards := range []bool{false, true} {
		b.Run(fmt.Sprintf("cards=%v", cards), func(b *testing.B) {
			f := start(b, 160, 50, many(200))
			f.load()
			if cards {
				f.press("v")
			}
			f.press("/")
			i := 0
			for b.Loop() {
				key := tea.KeyPressMsg{Code: 'a', Text: "a"}
				if i%2 == 1 {
					key = tea.KeyPressMsg{Code: tea.KeyBackspace}
				}
				i++
				f.model.Update(key)
				_ = f.model.View()
			}
		})
	}
}
