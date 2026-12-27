// The valid and invalid names follow herdr (src/app/agents.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package state

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestCheckAgentName(t *testing.T) {
	for _, name := range []string{"a", "reviewer-one", "reviewer_2", strings.Repeat("a", 32), "worker1", "w", "pn"} {
		if err := CheckAgentName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{
		"", " reviewer", "reviewer ", "reviewer one", "Reviewer", "1reviewer", "reviewer.one", strings.Repeat("a", 33),
		"reviewer\n", "w1:p1", "w1", "w12", "pn_5", "sp_1", "tb_a", "gr_2", "se_1",
	} {
		if err := CheckAgentName(name); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestAgentNameStaysWithThePane(t *testing.T) {
	s := New()
	sp, err := s.FindSpace(s.NewSpace("", ""))
	mustOK(t, err)
	first := sp.Tabs[0].PaneIDs()[0]
	second, err := s.SplitPane(first, Right, 0)
	mustOK(t, err)
	mustOK(t, s.RenamePane(first, "shell"))
	mustOK(t, s.NameAgent(first, "reviewer"))
	if err := s.NameAgent(second, "reviewer"); !errors.Is(err, ErrInvalid) {
		t.Errorf("a second reviewer: %v", err)
	}
	mustOK(t, s.MovePane(first, Move{NewSpace: true}))
	_, tab, err := s.FindPane(first)
	mustOK(t, err)
	if p := tab.Pane(first); p.AgentName != "reviewer" || p.Name != "shell" || s.AgentPane("reviewer") != first {
		t.Errorf("after the move: %+v", p)
	}
	valid(t, s)
	seq := s.EventSeq
	mustOK(t, s.NameAgent(first, "reviewer"))
	if s.EventSeq != seq {
		t.Error("the same name is an event")
	}
	mustOK(t, s.NameAgent(first, ""))
	mustOK(t, s.NameAgent(second, "reviewer"))
	mustOK(t, s.ClosePane(second))
	if s.AgentPane("reviewer") != "" {
		t.Error("the name outlives its pane")
	}
}

// Only a name that cannot be used is lost, never the session around it.
func TestSavedAgentNames(t *testing.T) {
	s := New()
	sp, err := s.FindSpace(s.NewSpace("", ""))
	mustOK(t, err)
	var panes []*Pane
	id := sp.Tabs[0].PaneIDs()[0]
	for range 3 {
		_, tab, err := s.FindPane(id)
		mustOK(t, err)
		panes = append(panes, tab.Pane(id))
		id, err = s.SplitPane(id, Down, 0)
		mustOK(t, err)
	}
	panes[0].AgentName, panes[1].AgentName, panes[2].AgentName = "one", "one", "Not A Name"
	raw, err := json.Marshal(Capture(s, nil))
	mustOK(t, err)
	var saved Saved
	mustOK(t, json.Unmarshal(raw, &saved))
	mustOK(t, saved.Check())
	if named := saved.Session.namedAgents(); len(named) != 1 || named[0].ID != panes[0].ID {
		t.Errorf("names after loading: %+v", named)
	}
}
