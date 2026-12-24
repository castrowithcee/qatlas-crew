package notify

import (
	"slices"
	"testing"
	"time"
)

var t0 = time.Unix(1000, 0)

func at(ms int) time.Time { return t0.Add(time.Duration(ms) * time.Millisecond) }

func TestQueue(t *testing.T) {
	type step struct {
		ms     int
		status string
	}
	tests := []struct {
		name  string
		first string
		steps []step
		want  []Kind
	}{
		{"waiting at attach is no news", "blocked", []step{{3000, "blocked"}}, nil},
		{"blocked", "working", []step{{0, "blocked"}}, []Kind{Blocked}},
		{"short change to blocked and back", "working", []step{{0, "blocked"}, {500, "working"}}, nil},
		{"short change away from blocked and back", "blocked", []step{{0, "working"}, {500, "blocked"}}, nil},
		{"done", "working", []step{{0, "done"}}, []Kind{Finished}},
		{"done after an answer", "blocked", []step{{0, "done"}}, []Kind{Finished}},
		{"done in view", "working", []step{{0, "idle"}}, nil},
		{"answered and at rest without work", "blocked", []step{{0, "idle"}}, nil},
		{"looked at afterwards", "working", []step{{0, "done"}, {2000, "idle"}}, []Kind{Finished}},
		{"rest without work", "unknown", []step{{0, "idle"}}, nil},
		{"one per change", "working", []step{{0, "blocked"}, {2000, "blocked"}}, []Kind{Blocked}},
		{"twice blocked", "working", []step{{0, "blocked"}, {2000, "working"}, {4000, "blocked"}},
			[]Kind{Blocked, Blocked}},
	}
	for _, tt := range tests {
		var q Queue
		q.Observe(t0, time.Second, map[string]string{"p": tt.first})
		var got []Kind
		take := func(now time.Time) {
			for _, c := range q.Due(now) {
				got = append(got, c.Kind)
			}
		}
		for _, s := range tt.steps {
			take(at(s.ms))
			q.Observe(at(s.ms), time.Second, map[string]string{"p": s.status})
		}
		take(at(10000))
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestQueueWaitsAndForgets(t *testing.T) {
	var q Queue
	q.Observe(t0, time.Second, nil)
	q.Observe(t0, time.Second, map[string]string{"new": "blocked", "gone": "blocked"})
	if got := q.Due(at(999)); len(got) != 0 || !q.Next().Equal(at(1000)) {
		t.Fatalf("too early: %v, next %v", got, q.Next())
	}
	q.Observe(at(999), time.Second, map[string]string{"new": "blocked"})
	if got := q.Due(at(1000)); !slices.Equal(got, []Change{{"new", Blocked}}) || !q.Next().IsZero() {
		t.Fatalf("got %v", got)
	}
}

func TestDecide(t *testing.T) {
	tests := []struct {
		visible, unfocused bool
		want               Effects
	}{
		{false, false, Effects{Toast: true, External: true, Sound: true}},
		{false, true, Effects{Toast: true, External: true, Sound: true}},
		{true, false, Effects{}},
		{true, true, Effects{External: true, Sound: true}},
	}
	for _, tt := range tests {
		if got := Decide(tt.visible, tt.unfocused); got != tt.want {
			t.Errorf("%v %v: got %+v", tt.visible, tt.unfocused, got)
		}
	}
}

func TestToasts(t *testing.T) {
	var s Toasts
	s.Add(t0, Toast{Pane: "a", Kind: Blocked, Title: "a1"})
	s.Add(t0, Toast{Pane: "b", Kind: Finished, Title: "b"})
	s.Add(at(100), Toast{Pane: "a", Kind: Finished, Title: "a2"})
	titles := func() string { x, _ := s.Shown(); return x.Title }
	if titles() != "b" || !s.Next().Equal(at(5100)) {
		t.Fatalf("shows %q until %v", titles(), s.Next())
	}
	s.Expire(at(5099))
	if titles() != "b" {
		t.Fatal("ended too early")
	}
	s.Expire(at(5100))
	if titles() != "a2" {
		t.Fatalf("shows %q", titles())
	}
	s.Close(at(5100))
	if _, ok := s.Shown(); ok || !s.Next().IsZero() {
		t.Fatal("not empty")
	}
}
