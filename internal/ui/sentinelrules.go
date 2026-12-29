package ui

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	keySentinelHint = "sentinel.hint"

	sentinelTests = "Refuses test commands such as go test or npm test and gives the agent the hint below. " +
		"It does not see tests that a recipe or program starts, like just test-fast."
	sentinelCopy = "Copy"
)

// sentinelRules are the rows of the rulebooks: the one for tests with its hint, then those of the user.
func sentinelRules(r api.SentinelRules) []settingsItem {
	if r.Tests.Name == "" { // a server without rules
		return nil
	}
	out := []settingsItem{{label: "Rules", head: true}}
	if r.Problem != "" {
		out = append(out, settingsItem{hint: clean(r.Problem, false)})
	}
	tests := ruleItem("Tests elsewhere", r.Tests)
	if tests.hint == "" {
		tests.hint = sentinelTests
		if r.Tests.Note != "" {
			tests.hint += " " + clean(r.Tests.Note, false)
		}
	}
	hint := clean(r.Hint, false)
	out = append(out, tests, settingsItem{key: keySentinelHint, label: "Hint",
		hint: "What the agent reads. Empty brings back the default.",
		controls: []settingsControl{{label: hint, kind: valueControl,
			run: func(m *Model, p *settingsPage) { p.edit(m, keySentinelHint, hint) }}}},
		settingsItem{label: "Your own version", hint: "Copies the rulebook for tests, so you can add or remove commands.",
			controls: []settingsControl{{label: sentinelCopy,
				run: func(m *Model, p *settingsPage) { m.changeRules(p, api.MethodSentinelCopy, nil) }}}})
	for _, b := range r.Own {
		it := ruleItem(clean(b.Name, false), b)
		if it.hint == "" {
			it.hint = clean(b.Path, false)
		}
		out = append(out, it)
	}
	return out
}

// ruleItem is the switch of one rulebook. One with a problem can only be switched off.
func ruleItem(label string, b api.SentinelRulebook) settingsItem {
	it := settingsItem{label: label, hint: clean(b.Problem, false)}
	if b.Problem != "" {
		it.state = "problem"
		if !b.On {
			return it
		}
	}
	it.controls = []settingsControl{switchOf(b.On, func(m *Model, p *settingsPage) {
		m.changeRules(p, api.MethodSentinelRule, api.SentinelRuleSwitch{Name: b.Name, On: !b.On})
	})}
	return it
}

// changeRules changes the rules on the machine of the server and reads the state again.
func (m *Model) changeRules(p *settingsPage, method string, params any) {
	p.note = ""
	request(m, method, params, func(made api.SentinelRulebook, err error) {
		switch {
		case err != nil:
			p.say(look.LevelCritical, "", clean(why(err), false))
		case method == api.MethodSentinelCopy:
			p.say(look.LevelSuccess, "", "Your version is "+clean(made.Path, false))
		}
		m.readSentinel(p, nil)
		m.relayout()
	})
}
