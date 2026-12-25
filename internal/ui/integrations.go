package ui

import (
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const integrationsIntro = "With an integration an agent reports its session, so that Crew knows which conversation " +
	"runs in which pane."

// integrationItems is the content of the section Integrations. Everything about the agents comes from the server, whose
// machine they are on.
func integrationItems(_ *Model, p *settingsPage) []settingsItem {
	out := []settingsItem{{hint: integrationsIntro}}
	if p.agents == nil {
		return append(out, settingsItem{hint: "Looking for agents..."})
	}
	for _, a := range p.agents {
		it := settingsItem{label: clean(a.Name, false), state: clean(api.IntegrationStateText(a.State), false),
			hint: clean(a.Problem, false)}
		button := func(label string, main, remove bool) {
			it.controls = append(it.controls, settingsControl{label: label, on: main,
				run: func(m *Model, p *settingsPage) { m.askIntegration(p, a, label, remove) }})
		}
		switch a.State {
		case api.IntegrationAvailable:
			button("Install", false, false)
		case api.IntegrationOutdated:
			button("Update", true, false)
			button("Remove", false, true)
		case api.IntegrationInstalled:
			button("Remove", false, true)
		}
		out = append(out, it)
	}
	return out
}

func (m *Model) loadIntegrations(p *settingsPage) {
	request(m, api.MethodIntegrationList, nil, func(res api.Integrations, err error) {
		if err != nil {
			p.note = clean(why(err), false)
		} else {
			p.agents = res.Integrations
		}
		m.relayout()
	})
}

// askIntegration asks the server which files the change touches, and shows them before anything is written.
func (m *Model) askIntegration(p *settingsPage, a api.Integration, verb string, remove bool) {
	p.note = ""
	section := p.section
	request(m, api.MethodIntegrationPreview, api.IntegrationPlan{ID: a.ID, Remove: remove},
		func(res api.IntegrationFiles, err error) {
			// A late answer never takes the place of what the user has opened since.
			switch {
			case m.pop != overlay(p) || p.section != section:
				return
			case err != nil:
				p.note = clean(why(err), false)
			case len(res.Files) == 0:
				p.note = "Nothing to change."
				m.loadIntegrations(p)
			default:
				m.show(&dialog{
					title: verb + " the integration for " + clean(a.Name, false) + "?", lines: integrationLines(res.Files),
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
			p.note = clean(why(err), false)
		}
		m.loadIntegrations(p)
		m.relayout()
	})
}
