package ui

import (
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	integrationsIntro = "Connected to Crew, an agent reports which conversation runs in which pane. Some agents also " +
		"report when they wait for you."
	integrationBenefit = "Connected, it continues after a restart."

	integrationConnect    = "Connect to Crew"
	integrationUpdate     = "Update connection"
	integrationDisconnect = "Disconnect"
)

// integrationItems is the content of the section Integrations. Everything about the agents comes from the server, whose
// machine they are on.
func integrationItems(_ *Model, p *settingsPage) []settingsItem {
	out := []settingsItem{{hint: integrationsIntro}}
	if p.agents == nil {
		return append(out, settingsItem{hint: "Looking for agents..."})
	}
	return append(out, integrationAgents(p)...)
}

// integrationItem is an agent with its integration.
func integrationItem(a api.Integration) settingsItem {
	name := clean(a.Name, false)
	it := settingsItem{label: name, state: clean(a.StateText(), false), hint: clean(a.Problem, false)}
	if it.hint == "" && a.Found() {
		it.hint = integrationBenefit
	}
	button := func(label, question string, main, remove bool) {
		it.controls = append(it.controls, settingsControl{label: label, on: main,
			run: func(m *Model, p *settingsPage) { m.askIntegration(p, a, label, question, remove) }})
	}
	disconnect := func() { button(integrationDisconnect, "Disconnect "+name+" from Crew?", false, true) }
	switch a.State {
	case api.IntegrationAvailable:
		button(integrationConnect, "Connect "+name+" to Crew?", false, false)
	case api.IntegrationOutdated:
		button(integrationUpdate, "Update the connection of "+name+" to Crew?", true, false)
		disconnect()
	case api.IntegrationInstalled:
		disconnect()
	}
	return it
}

func (m *Model) loadIntegrations(p *settingsPage) {
	request(m, api.MethodIntegrationList, nil, func(res api.Integrations, err error) {
		if err != nil {
			p.say(look.LevelCritical, "", clean(why(err), false))
		} else {
			p.agents = res.FoundFirst()
		}
		m.relayout()
	})
}

// askIntegration asks the server which files the change touches, and shows them before anything is written.
func (m *Model) askIntegration(p *settingsPage, a api.Integration, verb, question string, remove bool) {
	p.note = ""
	section := p.section
	request(m, api.MethodIntegrationPreview, api.IntegrationPlan{ID: a.ID, Remove: remove},
		func(res api.IntegrationFiles, err error) {
			// A late answer never takes the place of what the user has opened since.
			switch {
			case m.pop != overlay(p) || p.section != section:
				return
			case err != nil:
				p.say(look.LevelCritical, "", clean(why(err), false))
			case len(res.Files) == 0:
				p.say(look.LevelHint, "", "Nothing to change.")
				m.loadIntegrations(p)
			default:
				m.show(&dialog{
					title: question, lines: integrationLines(res.Files),
					buttons: []string{verb, "Cancel"}, under: p,
					accept: func(m *Model) { m.changeIntegration(p, a.ID, remove) },
				})
			}
			m.relayout()
		})
}

func integrationLines(files []api.IntegrationFile) []string {
	lines := []string{"Crew changes these files:"}
	copied := false
	for _, f := range files {
		lines = append(lines, clean(strings.TrimSpace(f.Action+" "+f.Path), false))
		if f.Backup != "" {
			copied = true
			lines = append(lines, "  copy kept in "+clean(f.Backup, false))
		}
	}
	if copied {
		lines = append(lines, "The copy is made before the file is changed.")
	} else {
		lines = append(lines, "A settings file is copied before it is changed.")
	}
	return append(lines, "Your own hooks stay.")
}

func (m *Model) changeIntegration(p *settingsPage, id string, remove bool) {
	method := api.MethodIntegrationInstall
	if remove {
		method = api.MethodIntegrationRemove
	}
	request(m, method, api.IntegrationRef{ID: id}, func(_ api.IntegrationFiles, err error) {
		if err != nil {
			p.say(look.LevelCritical, "", clean(why(err), false))
		}
		m.loadIntegrations(p)
		m.relayout()
	})
}
