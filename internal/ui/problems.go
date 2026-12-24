package ui

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// maxReason cuts a reason, which may quote the settings file at any length.
const maxReason = 200

// configProblems is what is wrong in the settings files of this machine and of
// the server, each once, under a line with their number. It is nil without any.
func (m *Model) configProblems(server []string) []string {
	var found []string
	if a := m.side.Alerts; a != nil && a.Problems != nil {
		for _, p := range a.Problems() {
			found = append(found, p.Error())
		}
	}
	var out []string
	for _, p := range append(found, server...) {
		if p = m.method.Truncate(clean(p, false), maxReason, "…"); !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	switch len(out) {
	case 0:
		return nil
	case 1:
		return append([]string{"1 error in the settings"}, out...)
	}
	return append([]string{fmt.Sprintf("%d errors in the settings", len(out))}, out...)
}

// checkConfig shows what is wrong in the settings at the start. A server that
// cannot tell leaves what this machine knows.
func (m *Model) checkConfig() {
	m.problems = m.configProblems(nil)
	m.client.Call(api.MethodConfigCheck, nil, func(res json.RawMessage, err error) {
		var out api.ConfigReloaded
		if err == nil && json.Unmarshal(res, &out) == nil {
			m.problems = m.configProblems(out.Problems)
			m.relayout()
		}
	})
}
