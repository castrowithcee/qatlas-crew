package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	sectionSentinel = "Sentinel"

	sentinelIntro = "Checks what an agent is about to run in Crew and refuses what would destroy work or read " +
		"secrets. The agent reads why."
	sentinelLimit = "It guards against mistakes and is not a security boundary: it does not see what a program or " +
		"script does inside."
	sentinelFailing = "If the check cannot run, Sentinel refuses the command and says how to switch it off."
	sentinelNoHook  = "Sentinel cannot protect this agent yet."

	sentinelSwitchOn  = "Switch on"
	sentinelSwitchOff = "Switch Sentinel off"
	sentinelRenew     = "Renew hook"
)

// sentinelItems is the content of the section Sentinel. Like the integrations it is about the machine of the server.
func sentinelItems(_ *Model, p *settingsPage) []settingsItem {
	out := []settingsItem{{hint: sentinelIntro}, {hint: sentinelLimit}}
	s := p.sentinel
	switch {
	case p.noSentinel:
		return append(out, settingsItem{hint: "Not available on this machine."})
	case s == nil:
		return append(out, settingsItem{hint: "Looking for Node and agents..."})
	}
	out = append(out, sentinelSwitch(s), sentinelNode(s))
	out = append(out, sentinelAgents(s, p.agents)...)
	return append(out, sentinelRules(s.Rules)...)
}

func sentinelSwitch(s *api.Sentinel) settingsItem {
	it := settingsItem{label: "Protect agents", hint: "On this machine. Your own hooks stay as they are."}
	flip := func(on bool) func(*Model, *settingsPage) {
		return func(m *Model, p *settingsPage) { m.askSentinel(p, on) }
	}
	if s.Problem != "" { // on or off is unknown, only off can be chosen
		it.state, it.hint = "the switch cannot be read", clean(s.Problem, false)
		it.controls = []settingsControl{{label: sentinelSwitchOff, run: flip(false)}}
		return it
	}
	it.controls = []settingsControl{switchOf(s.Enabled, flip(!s.Enabled))}
	return it
}

// sentinelAgents are the agents Sentinel can protect, then the others that the machine has.
func sentinelAgents(s *api.Sentinel, others []api.Integration) []settingsItem {
	var out []settingsItem
	for _, a := range s.Agents {
		if !a.Found && !s.Enabled && a.Hook == string(integration.GuardMissing) {
			continue
		}
		it := settingsItem{label: clean(a.Name, false), state: "protected"}
		switch {
		case a.Unknown:
			it.state, it.hint = "not confirmed", clean(a.Reason, false)
		case !a.Protected:
			it.state, it.hint = "not protected", clean(a.Reason, false)
		}
		switch {
		case a.Note == "":
		case it.hint == "":
			it.hint = clean(a.Note, false)
		default:
			it.hint += ". " + clean(a.Note, false)
		}
		if s.Enabled && a.Found && a.Hook != string(integration.GuardPresent) {
			it.controls = []settingsControl{{label: sentinelRenew, on: true,
				run: func(m *Model, p *settingsPage) {
					p.note = ""
					m.changeSentinel(p, api.MethodSentinelEnable)
				}}}
		}
		out = append(out, it)
	}
	for _, o := range others {
		supported := slices.ContainsFunc(s.Agents, func(a api.SentinelAgent) bool { return a.ID == o.ID })
		if o.Found() && !supported {
			out = append(out, settingsItem{label: clean(o.Name, false), state: "not protected", hint: sentinelNoHook})
		}
	}
	return out
}

func (m *Model) loadSentinel(p *settingsPage) {
	m.loadIntegrations(p) // for the agents without support
	m.readSentinel(p, nil)
}

// readSentinel reads the state and follows a download that runs. then runs after a state that was read.
func (m *Model) readSentinel(p *settingsPage, then func()) {
	section := p.section
	request(m, api.MethodSentinelStatus, nil, func(res api.Sentinel, err error) {
		p.noSentinel = refusedWith(err, api.CodeUnknownMethod)
		switch {
		case p.noSentinel:
			if m.pop == overlay(p) && p.section == section {
				m.tellOutdated(m.machine.now.ID, sectionSentinel)
			}
		case err != nil:
			p.say(look.LevelCritical, "", clean(why(err), false))
		default:
			p.sentinel = &res
			if d := res.Node.Download; d != nil && d.Running {
				m.followDownload(p)
			}
			if then != nil {
				then()
			}
		}
		m.relayout()
	})
}

// askSentinel asks the server which files switching touches. Switching on is always confirmed, switching off only if
// a file changes.
func (m *Model) askSentinel(p *settingsPage, on bool) {
	p.note = ""
	if on && p.sentinel != nil && p.sentinel.Node.Problem != "" && p.sentinel.Node.Release != nil {
		if d := p.sentinel.Node.Download; d == nil || !d.Running {
			m.askDownload(p, true)
		}
		return
	}
	section := p.section
	method, verb, question := api.MethodSentinelEnable, sentinelSwitchOn, "Protect agents on this machine?"
	if !on {
		method, verb, question = api.MethodSentinelDisable, sentinelSwitchOff,
			"Stop protecting agents on this machine?"
	}
	request(m, api.MethodSentinelPreview, api.SentinelPlan{Off: !on},
		func(res api.IntegrationFiles, err error) {
			// A late answer never takes the place of what the user has opened since.
			switch {
			case m.pop != overlay(p) || p.section != section:
				return
			case err != nil:
				p.say(look.LevelCritical, "", clean(why(err), false))
			case !on && len(res.Files) == 0:
				m.changeSentinel(p, method)
			default:
				lines := []string{"No file changes."}
				if len(res.Files) > 0 {
					lines = integrationLines(res.Files)
				}
				if on {
					lines = append(lines, sentinelFailing)
					lines = append(lines, sentinelNotes(p.sentinel)...)
				}
				m.show(&dialog{
					title: question, lines: lines, buttons: []string{verb, "Cancel"}, under: p,
					accept: func(m *Model) { m.changeSentinel(p, method) },
				})
			}
			m.relayout()
		})
}

// sentinelNotes is what to know about the agents of the machine before switching on.
func sentinelNotes(s *api.Sentinel) []string {
	var out []string
	if s != nil {
		for _, a := range s.Agents {
			if a.Found && a.Note != "" {
				out = append(out, clean(a.Note, false))
			}
		}
	}
	return out
}

// changeSentinel reads the state again also after an error: switching off removes what it can.
func (m *Model) changeSentinel(p *settingsPage, method string) {
	request(m, method, nil, func(_ api.IntegrationFiles, err error) {
		if err != nil {
			p.say(look.LevelCritical, "", clean(why(err), false))
		}
		m.readSentinel(p, nil)
		m.relayout()
	})
}
