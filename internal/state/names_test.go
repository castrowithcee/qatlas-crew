package state

import (
	"encoding/json"
	"testing"
)

func TestGivenAndAutomaticNames(t *testing.T) {
	s := New()
	id := s.NewSpace("", "")
	sp, _ := s.FindSpace(id)
	mustOK(t, s.FollowName(id, "repo"))
	if !sp.AutoName || sp.Name != "repo" {
		t.Fatalf("space %+v", sp)
	}
	mustOK(t, s.RenameSpace(id, "mine"))
	mustOK(t, s.FollowName(id, "other"))
	if sp.AutoName || sp.Name != "mine" {
		t.Errorf("a given name followed: %+v", sp)
	}
	mustOK(t, s.RenameSpace(id, " "))
	mustOK(t, s.FollowName(id, "other"))
	if !sp.AutoName || sp.Name != "other" {
		t.Errorf("an emptied name did not follow: %+v", sp)
	}
}

func TestTabsCountByPosition(t *testing.T) {
	s := New()
	sp, _ := s.FindSpace(s.NewSpace("a", ""))
	second, _ := s.NewTab(sp.ID, "", "")
	third, _ := s.NewTab(sp.ID, "", "")
	mustOK(t, s.CloseTab(second))
	_, _ = s.NewTab(sp.ID, "", "")
	names := func() (out string) {
		for _, tab := range sp.Tabs {
			out += sp.TabName(tab) + " "
		}
		return out
	}
	if got := names(); got != "1 2 3 " {
		t.Errorf("tabs %q", got)
	}
	mustOK(t, s.RenameTab(third, "logs"))
	mustOK(t, s.MoveTab(third, sp.ID, 0))
	if got := names(); got != "logs 2 3 " {
		t.Errorf("tabs %q", got)
	}
	mustOK(t, s.RenameTab(third, ""))
	if got := names(); got != "1 2 3 " {
		t.Errorf("tabs %q", got)
	}
}

func TestOlderSavedNames(t *testing.T) {
	old := `{"session":{"id":"se_1","next_id":9,"spaces":[
		{"id":"sp_2","name":"proj","tabs":[{"id":"tb_3","name":"1","root":{"pane":{"id":"pa_4"}},"cols":80,"rows":24},
			{"id":"tb_5","name":"logs","root":{"pane":{"id":"pa_6"}},"cols":80,"rows":24}]},
		{"id":"sp_7","name":"build","tabs":[{"id":"tb_8","name":"2","root":{"pane":{"id":"pa_9"}},"cols":80,"rows":24}]}]},
		"panes":{"pa_4":{"dir":"/home/x/proj"},"pa_9":{"dir":"C:\\work\\proj"}}}`
	var v Saved
	mustOK(t, json.Unmarshal([]byte(old), &v))
	mustOK(t, v.Check())
	a, b := v.Session.Spaces[0], v.Session.Spaces[1]
	if !a.AutoName || b.AutoName || a.Tabs[0].Name != "" || a.Tabs[1].Name != "logs" || b.Tabs[0].Name != "" {
		t.Errorf("spaces %+v %+v", a, b)
	}

	a.AutoName = false // a given name like the folder stays given
	a.Tabs[0].Name = "7"
	data, err := json.Marshal(Capture(v.Session, v.Panes))
	mustOK(t, err)
	var again Saved
	mustOK(t, json.Unmarshal(data, &again))
	if a = again.Session.Spaces[0]; a.AutoName || a.Tabs[0].Name != "7" {
		t.Errorf("a new state was taken for an older one: %+v", a)
	}

	for _, broken := range []string{`{"session":null}`, `{"session":{"spaces":[null,{"tabs":[null,{}]}]}}`} {
		mustOK(t, json.Unmarshal([]byte(broken), &v))
	}
}
