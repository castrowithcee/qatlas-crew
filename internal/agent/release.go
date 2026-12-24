package agent

import "time"

// The rules for giving up what an integration reported follow herdr
// (src/terminal/state.rs, Apache-2.0, see THIRD_PARTY_NOTICES.md).

// Release forgets the status and the session that the integration of source
// reported, so that the screen decides again. An empty source or agent matches
// any. A number that is not higher than the last one of the source is dropped;
// 0 stands for none.
func (t *Tracker) Release(now time.Time, source, agent string, seq uint64) {
	k := &t.sessions
	matches := func(a string) bool {
		return (source == "" || source == sourcePrefix+a) && (agent == "" || agent == a)
	}
	var held string
	report := t.integration != nil && matches(t.names(t.integration))
	session := k.current != nil && matches(k.current.Agent)
	switch {
	case session:
		held = k.current.Source
	case report:
		held = sourcePrefix + t.names(t.integration)
	default:
		return
	}
	if seq != 0 {
		if seq <= k.seqs[held] {
			return
		}
		if k.seqs == nil {
			k.seqs = map[string]uint64{}
		}
		k.seqs[held] = seq
	}
	k.reported = now
	if session {
		k.current, k.live = nil, false
	}
	if report {
		t.SetIntegration(nil)
	}
}
