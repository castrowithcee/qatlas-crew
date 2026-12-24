package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func ptr[T any](v T) *T { return &v }

func values(kv ...string) map[string]*string {
	out := map[string]*string{}
	for i := 0; i < len(kv); i += 2 {
		out[kv[i]] = &kv[i+1]
	}
	return out
}

// metaPane is a pane that reports are made about.
type metaPane struct {
	c    *testClient
	pane state.ID
}

func startMetaPane(t *testing.T) metaPane {
	t.Helper()
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	fake.next(t)
	return metaPane{c, made.Pane}
}

func (m metaPane) reported() api.Reported {
	for _, p := range m.c.state().Panes {
		if p.ID == m.pane && p.Reported != nil {
			return *p.Reported
		}
	}
	return api.Reported{}
}

func (m metaPane) report(p api.PaneReportMetadata) {
	p.Pane = m.pane
	m.c.must(api.MethodPaneReportMetadata, p, nil)
}

func TestReportMetadata(t *testing.T) {
	m := startMetaPane(t)
	m.report(api.PaneReportMetadata{Source: "a", Title: " one\x1b[31m " + strings.Repeat("x", 100), Seq: ptr(uint64(2)),
		Tokens: values("build", "ok\n", "blank", " ")})
	got := m.reported()
	if len([]rune(got.Title)) != maxMetaText || strings.ContainsRune(got.Title, 0x1b) || got.Tokens["build"] != "ok" ||
		len(got.Tokens) != 1 {
		t.Fatalf("reported %+v", got)
	}
	m.report(api.PaneReportMetadata{Source: "a", Title: "stale", Seq: ptr(uint64(1))})
	if m.reported().Title == "stale" {
		t.Error("an older report was taken")
	}
	m.report(api.PaneReportMetadata{Source: "b", Title: "newer", DisplayAgent: "bot"})
	if got = m.reported(); got.Title != "newer" || got.DisplayAgent != "bot" {
		t.Errorf("newest wins: %+v", got)
	}
	m.report(api.PaneReportMetadata{Source: "b", ClearTitle: true, Tokens: map[string]*string{"build": nil}})
	if got = m.reported(); !strings.HasPrefix(got.Title, "one") || got.DisplayAgent != "bot" || got.Tokens != nil {
		t.Errorf("after clearing: %+v", got)
	}
}

func TestMetadataGuardsAndTime(t *testing.T) {
	m := startMetaPane(t)
	// Guards hide what does not fit the pane.
	m.report(api.PaneReportMetadata{Source: "c", Agent: "claude", Title: "guarded"})
	m.report(api.PaneReportMetadata{Source: "d", AppliesToSource: "qcrew:claude", Title: "guarded too"})
	m.report(api.PaneReportMetadata{Source: "qcrew:claude", Title: "integration"})
	if got := m.reported(); got.Title == "guarded" || got.Title == "guarded too" || got.Title == "integration" {
		t.Errorf("guarded: %+v", got)
	}

	m.report(api.PaneReportMetadata{Source: "t", Title: "short", TTL: ptr(uint64(20)), Tokens: values("t", "v")})
	testutil.WaitFor(t, deadline, "the end of the time to live", func() bool {
		r := m.reported()
		return r.Title != "short" && r.Tokens == nil
	})

}

func TestMetadataIsRefused(t *testing.T) {
	m := startMetaPane(t)
	for name, p := range map[string]api.PaneReportMetadata{
		"no source":    {Title: "x"},
		"bad source":   {Source: "a b", Title: "x"},
		"long source":  {Source: strings.Repeat("s", 81), Title: "x"},
		"nothing":      {Source: "a"},
		"set, clear":   {Source: "a", Title: "x", ClearTitle: true},
		"state":        {Source: "a", StateLabels: map[string]string{"busy": "x"}},
		"token name":   {Source: "a", Tokens: values("a b", "v")},
		"no time":      {Source: "a", Title: "x", TTL: ptr(uint64(0))},
		"long time":    {Source: "a", Title: "x", TTL: ptr(uint64(maxTTL + 1))},
		"unknown pane": {Source: "a", Title: "x", Pane: "pn_999"},
	} {
		if p.Pane == "" {
			p.Pane = m.pane
		}
		if m.c.call(api.MethodPaneReportMetadata, p, nil) == nil {
			t.Errorf("%s was taken", name)
		}
	}

}

func TestMetadataTokensAreBounded(t *testing.T) {
	m := startMetaPane(t)
	// Tokens are bounded per report and in all.
	many := func(from, n int) api.PaneReportMetadata {
		p := api.PaneReportMetadata{Pane: m.pane, Source: "m", Tokens: map[string]*string{}}
		for i := from; i < from+n; i++ {
			p.Tokens[fmt.Sprint("k", i)] = ptr("v")
		}
		return p
	}
	if m.c.call(api.MethodPaneReportMetadata, many(0, maxTokensAtOnce+1), nil) == nil {
		t.Error("too many at once")
	}
	m.c.must(api.MethodPaneReportMetadata, many(0, 16), nil)
	m.c.must(api.MethodPaneReportMetadata, many(16, 16), nil)
	if m.c.call(api.MethodPaneReportMetadata, many(32, 1), nil) == nil {
		t.Error("too many in all")
	}
}

func TestReportSpaceMetadata(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	report := api.SpaceReportMetadata{Space: made.Space, Source: "ci", Tokens: values("pr", "7")}
	c.must(api.MethodSpaceReportMetadata, report, nil)
	c.waitEvent("space.metadata", func(e api.Event) bool { return e.Tokens["pr"] == "7" })
	if got := c.state().SpaceTokens[made.Space]["pr"]; got != "7" {
		t.Errorf("tokens %q", got)
	}
	report.Tokens, report.TTL = values("pr", "8"), ptr(uint64(20))
	c.must(api.MethodSpaceReportMetadata, report, nil)
	testutil.WaitFor(t, deadline, "the end of the time to live", func() bool { return c.state().SpaceTokens == nil })
	report.Space = "sp_999"
	if c.call(api.MethodSpaceReportMetadata, report, nil) == nil {
		t.Error("an unknown space was taken")
	}
}

// Adapted from herdr (src/metadata_tokens.rs, Apache-2.0, see
// THIRD_PARTY_NOTICES.md).
func TestSequenceSourcesAreBounded(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	report := func(source string, seq uint64) error {
		return c.call(api.MethodSpaceReportMetadata, api.SpaceReportMetadata{
			Space: made.Space, Source: source, Seq: &seq, Tokens: values("k", "v")}, nil)
	}
	for i := range maxSources {
		if err := report(fmt.Sprint("source-", i), 1); err != nil {
			t.Fatal(err)
		}
	}
	if report("one-too-many", 1) == nil {
		t.Error("one source too many was taken")
	}
	if err := report("source-0", 2); err != nil {
		t.Error(err)
	}
}
