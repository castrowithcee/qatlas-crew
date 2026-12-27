package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// format1 loads a session that an earlier version has saved.
func format1(t *testing.T, name string) *Session {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "format1", name+".json"))
	mustOK(t, err)
	var file struct {
		Format int
		Data   Saved
	}
	mustOK(t, json.Unmarshal(raw, &file))
	if file.Format != 1 {
		t.Fatalf("%s has format %d", name, file.Format)
	}
	mustOK(t, file.Data.Check())
	return file.Data.Session
}

func TestSplitTabsOfFormat1GetATabForEachPane(t *testing.T) {
	type tab struct{ id, name, pane, back ID }
	for name, want := range map[string]struct {
		tabs  []tab
		focus ID
		next  ID // the tab in sight once the focused pane has closed
	}{
		"one": {[]tab{{"tb_3", "", "pn_4", ""}}, "pn_4", ""},
		"two": {[]tab{{"tb_3", "dev", "pn_4", ""}, {"tb_9", "server", "pn_7", ""}, {"tb_5", "notes", "pn_6", ""}}, "pn_7", "tb_3"},
		"four": {[]tab{{"tb_3", "", "pn_4", ""}, {"tb_b", "logs", "pn_8", ""}, {"tb_c", "", "pn_7", ""},
			{"tb_d", "tests", "pn_9", ""}, {"tb_5", "last", "pn_6", ""}}, "pn_6", "tb_d"},
		"zoom": {[]tab{{"tb_3", "", "pn_4", ""}, {"tb_8", "wide", "pn_5", ""}, {"tb_9", "", "pn_6", ""}}, "pn_5", "tb_3"},
		"cover": {[]tab{{"tb_3", "", "pn_4", ""}, {"tb_a", "build", "pn_7", ""}, {"tb_b", "", "pn_8", "tb_a"},
			{"tb_5", "other", "pn_6", ""}}, "pn_8", "tb_a"},
		"group": {[]tab{{"tb_3", "", "pn_4", ""}, {"tb_6", "login", "pn_7", ""}, {"tb_a", "watch", "pn_8", ""}}, "pn_7", "tb_3"},
		"agent": {[]tab{{"tb_3", "", "pn_4", ""}, {"tb_7", "", "pn_5", ""}}, "pn_5", "tb_3"},
	} {
		t.Run(name, func(t *testing.T) {
			s := format1(t, name)
			sp := s.Spaces[0]
			var got []tab
			for _, tb := range sp.Tabs {
				got = append(got, tab{tb.ID, ID(tb.Name), tb.Pane.ID, tb.Back})
			}
			if !slices.Equal(got, want.tabs) || len(sp.Stacks()) != 1 || sp.Zoomed {
				t.Errorf("tabs %q\nwant %q", got, want.tabs)
			}
			mustOK(t, s.Attach("c", 120, 40))
			valid(t, s)
			at(t, s, "c", want.focus)
			roundTrip(t, s)
			if want.next != "" {
				mustOK(t, s.ClosePane(want.focus))
				wantShown(t, s, "c", want.next, want.next)
			}
		})
	}
	if s := format1(t, "group"); s.Spaces[0].Tabs[0].Group != "" || s.Spaces[0].Tabs[2].Group != "gr_5" {
		t.Errorf("groups of %+v", s.Spaces[0].Tabs)
	}
	if s := format1(t, "agent"); s.Spaces[0].Tabs[1].Pane.AgentName != "reviewer" {
		t.Errorf("agent %+v", s.Spaces[0].Tabs[1])
	}
}

func TestSplitTabsStayInTheirStack(t *testing.T) {
	s := format1(t, "stacks")
	sp := s.Spaces[0]
	stacks := sp.Stacks()
	first, second := tabIDs(sp.StackTabs(stacks[0].ID)), tabIDs(sp.StackTabs(stacks[1].ID))
	if len(stacks) != 2 || !slices.Equal(first, []ID{"tb_4", "tb_b"}) || !slices.Equal(second, []ID{"tb_8", "tb_c"}) {
		t.Errorf("tabs %v and %v", first, second)
	}
	mustOK(t, s.Attach("c", 120, 40))
	valid(t, s)
	wantShown(t, s, "c", "tb_8", "tb_b", "tb_8") // in each stack the pane that had the focus
}

// A zoomed pane in a tab nobody has used is what was in sight, if its tab was.
func TestZoomedPaneOfAnUnusedTab(t *testing.T) {
	const split = `"zoomed":"pn_5","cols":80,"rows":24,"root":{"axis":1,"ratio":0.5,"first":{"pane":{"id":"pn_4"}},"second":{"pane":{"id":"pn_5"}}}`
	const plain = `"cols":80,"rows":24,"root":{"pane":{"id":"pn_7"}}`
	for tabs, want := range map[string]ID{
		`{"id":"tb_3",` + split + `},{"id":"tb_6",` + plain + `}`: "pn_5",
		`{"id":"tb_6",` + plain + `},{"id":"tb_3",` + split + `}`: "pn_7",
	} {
		var v Saved
		mustOK(t, json.Unmarshal([]byte(`{"names":true,"session":{"id":"se_1","next_id":9,"spaces":[{"id":"sp_2","name":"a","tabs":[`+tabs+`]}]}}`), &v))
		mustOK(t, v.Check())
		mustOK(t, v.Session.Attach("c", 80, 24))
		at(t, v.Session, "c", want)
	}
}

func TestBrokenTabsAreRefused(t *testing.T) {
	for name, tab := range map[string]string{
		"nothing": `null`, "no root": `{"id":"tb_3"}`, "no pane": `{"id":"tb_3","root":{}}`,
		"half":     `{"id":"tb_3","root":{"first":{"pane":{"id":"pn_4"}}}}`,
		"both":     `{"id":"tb_3","root":{"pane":{"id":"pn_4"},"first":{"pane":{"id":"pn_5"}},"second":{"pane":{"id":"pn_6"}}}}`,
		"repeated": `{"id":"tb_3","root":{"first":{"pane":{"id":"pn_4"}},"second":{"pane":{"id":"pn_4"}}}}`,
		"nameless": `{"id":"tb_3","root":{"pane":{}}}`,
	} {
		var v Saved
		err := json.Unmarshal([]byte(`{"session":{"id":"se_1","next_id":9,"spaces":[{"id":"sp_2","name":"a","tabs":[`+tab+`]}]}}`), &v)
		if err == nil {
			err = v.Check()
		}
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A client of v0.3.0 reads the tabs of this server, whose pane is a leaf to it.
func TestTabIsWrittenAsBeforeTabsHadOnePane(t *testing.T) {
	s, tab, pane := newTab(t)
	mustOK(t, s.RenamePane(pane, "logs"))
	b, err := json.Marshal(s.Spaces)
	mustOK(t, err)
	type node struct { // as v0.3.0 has them
		Pane *struct {
			ID   ID
			Name string
		}
		First, Second *json.RawMessage
	}
	var old []struct {
		Tabs []struct {
			ID     ID
			Name   string
			Root   *node
			Zoomed ID
			Cols   int
			Rows   int
		}
	}
	mustOK(t, json.Unmarshal(b, &old))
	got := old[0].Tabs[0]
	if got.ID != tab.ID || got.Cols != tab.Cols || got.Rows != tab.Rows || got.Zoomed != "" ||
		got.Root == nil || got.Root.Pane == nil || got.Root.Pane.ID != pane || got.Root.Pane.Name != "logs" ||
		got.Root.First != nil || got.Root.Second != nil {
		t.Errorf("written as %s", b)
	}
}

func TestTabsOpenedFromAnotherCloseInAnyOrder(t *testing.T) {
	for _, lowerFirst := range []bool{true, false} {
		s, tab, _ := newTab(t)
		_, err := s.NewTabIn(tab.Stack, "", "")
		mustOK(t, err)
		mustOK(t, s.Attach("c", 80, 24))
		lower, err := s.NewTabFrom(tab.ID)
		mustOK(t, err)
		upper, err := s.NewTabFrom(lower)
		mustOK(t, err)
		mustOK(t, s.SelectTab("c", upper))
		order := []ID{upper, lower}
		if lowerFirst {
			order = []ID{lower, upper}
		}
		for _, id := range order {
			mustOK(t, s.CloseTab(id))
		}
		valid(t, s)
		wantShown(t, s, "c", tab.ID, tab.ID)
	}
}
