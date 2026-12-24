package agent

import (
	"testing"
	"time"
)

// Adapted from herdr (src/terminal/state.rs, Apache-2.0, see
// THIRD_PARTY_NOTICES.md): a release for another agent or an older number
// changes nothing.
func TestRelease(t *testing.T) {
	tr := NewTracker(bundled(t))
	now := time.Unix(1000, 0)
	tr.Program(now, 1, Front{Agent: "claude", Other: true})
	tr.Report(now, SessionReport{Source: "qcrew:claude", Agent: "claude", ID: "s", Seq: 5, State: Blocked})
	if tr.Session() == nil || tr.Status().State != Blocked {
		t.Fatalf("report not taken: %+v", tr.Status())
	}
	tr.Release(now, "qcrew:codex", "", 0)
	tr.Release(now, "", "codex", 0)
	tr.Release(now, "qcrew:claude", "claude", 5)
	if tr.Session() == nil || tr.Status().State != Blocked {
		t.Fatal("released without cause")
	}
	tr.Release(now, "", "", 6)
	if tr.Session() != nil || tr.Status().State == Blocked || tr.Status().Agent != "claude" {
		t.Errorf("after the release: %+v, session %v", tr.Status(), tr.Session())
	}
}
