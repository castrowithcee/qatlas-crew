package overview

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// measuredRepos imitates overview.large for several repositories and keeps what was asked.
type measuredRepos struct {
	byRepo map[string]api.OverviewLarge
	asked  []string
}

func (m *measuredRepos) read(raw json.RawMessage) (any, string) {
	var p api.OverviewLargeRead
	_ = json.Unmarshal(raw, &p)
	m.asked = append(m.asked, p.Repo)
	return m.byRepo[p.Repo], ""
}

func manyBig(revision string, n int) api.OverviewLarge {
	var entries []api.OverviewLargeEntry
	for i := range n {
		entries = append(entries, bigFile(fmt.Sprintf("pkg/f%02d.go", i), 900-i, 30000, 20))
	}
	return answerOf(revision, entries...)
}

// listed shows the list of several repositories, of which code has one and broken many things over the limits.
func listed(t testing.TB, width int, lacks ...string) (*fixture, *measuredRepos) {
	t.Helper()
	m := &measuredRepos{byRepo: map[string]api.OverviewLarge{
		"": answerOf("1"), "code": manyBig("1", 1), "broken": manyBig("1", 40), "tree": manyBig("1", 7)}}
	d := demo()
	d.byName["broken"] = simple("main")
	d.large = m.read
	f := start(t, width, 30, d, lacks...)
	f.open()
	return f, m
}

func TestLargeSignsInTheList(t *testing.T) {
	for _, width := range []int{40, 100, 160} {
		f, m := listed(t, width)
		f.wait("the numbers", func() bool { return f.shows("▲ 40") })
		// The linked working tree inside shows with its repository and is not measured by itself.
		if !slices.Equal(m.asked, []string{"", "code", "broken"}) {
			t.Errorf("asked %q", m.asked)
		}
		f.snapshot("large_list" + strconv.Itoa(width))
		f.key("v")
		f.snapshot("large_cards" + strconv.Itoa(width))
		f.key("v")
	}
}

func TestLargeFilterAndNews(t *testing.T) {
	f, _ := listed(t, 100)
	f.wait("the numbers", func() bool { return f.shows("too large 2") })
	f.click("too large 2")
	if f.shows("code ▲") || !f.shows("broken") || f.shows("Changes  trunk") {
		t.Errorf("filtered:\n%q", f.screen())
	}
	sp, _ := f.client.Tab()
	f.server.Large(sp.ID, api.OverviewLargeNews{Repo: "code", Revision: "2"})
	f.wait("the news", func() bool { return f.shows("too large 1") })
}

func TestLargeSignsAreNotShownByAnOlderServer(t *testing.T) {
	f, m := listed(t, 100, proto.CapLargeFiles)
	f.sync()
	if f.shows("▲") || f.shows("too large") || len(m.asked) != 0 {
		t.Errorf("asked %q:\n%q", m.asked, f.screen())
	}
}

// paged is the page of the single repository of a folder.
func paged(t testing.TB, width int, answer api.OverviewLarge, lacks ...string) (*fixture, *measured) {
	t.Helper()
	m := &measured{answer: answer}
	d := &fake{repos: []string{""}, byName: map[string]api.OverviewRepo{"": simple("main")}}
	d.large = m.read
	f := start(t, width, 40, d, lacks...)
	f.open()
	f.sync()
	return f, m
}

func TestLargeSectionOfTheRepositoryPage(t *testing.T) {
	for _, width := range []int{40, 100, 160} {
		f, _ := paged(t, width, overLimits().answer)
		f.wait("the section", func() bool { return f.shows("Show all 5") })
		f.snapshot("large_page" + strconv.Itoa(width))
	}
	f, m := paged(t, 100, answerOf("1"))
	f.wait("the section", func() bool { return f.shows("Nothing is over its limit") })
	if !f.shows("Show sizes") {
		t.Error("no way to the sizes")
	}
	m.set(manyBig("2", 1))
	sp, _ := f.client.Tab()
	f.server.Large(sp.ID, api.OverviewLargeNews{Revision: "2", Files: 1})
	f.wait("the entry", func() bool { return f.shows("f00.go  900 of 500 lines") && f.shows("Show all 1") })
	f.click("f00.go  900")
	if f.area.at.large == nil {
		t.Fatal("the page of large files did not open")
	}
}

func TestLargeSectionStaysAwayWhenOffOrOld(t *testing.T) {
	for name, f := range map[string]*fixture{
		"off": first(paged(t, 100, api.OverviewLarge{Off: true, Revision: "off"})),
		"old": first(paged(t, 100, overLimits().answer, proto.CapLargeFiles)),
	} {
		if f.shows("Large files") {
			t.Errorf("%s: %q", name, f.screen())
		}
	}
}

func first(f *fixture, _ *measured) *fixture { return f }

func TestLargeTooltipsNameTheLimit(t *testing.T) {
	f, _ := showLarge(t, 160, 20, overLimits())
	f.sync()
	var tips []string
	for _, s := range f.area.limits[:2] {
		_, _, ok := f.area.TipAt(s.rect.X, s.rect.Y)
		if !ok {
			t.Errorf("no tooltip at %+v", s.rect)
		}
		tips = append(tips, s.id)
	}
	if !slices.Equal(tips, []string{"Limit 500", "Limit 20,000"}) {
		t.Errorf("tips %q", tips)
	}
}
