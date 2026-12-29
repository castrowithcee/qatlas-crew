package ui

import (
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	installAgent     = "Install agent"
	installConfirm   = "Install"
	notInstalledHead = "Not installed"
	noIntegration    = "Crew has no integration for it."
)

// installView is what the section Integrations knows about installing agents.
type installView struct {
	list *api.AgentInstalls // nil until the server has answered, or if it cannot install
	// then is the agent to ask about once Node has been downloaded for it.
	then     string
	download *api.SentinelDownload
}

func (v installView) agent(id string) (api.AgentInstall, bool) {
	if v.list == nil {
		return api.AgentInstall{}, false
	}
	i := slices.IndexFunc(v.list.Agents, func(a api.AgentInstall) bool { return a.ID == id })
	if i < 0 {
		return api.AgentInstall{}, false
	}
	return v.list.Agents[i], true
}

// connectAgent opens the section Integrations and asks to connect the agent. It and integrationsAt are set at the start,
// since the sections lead here and could not name themselves.
var (
	connectAgent   func(*Model, api.Integration)
	integrationsAt int
)

func init() {
	integrationsAt = slices.IndexFunc(settingsSections,
		func(s settingsSection) bool { return s.name == sectionIntegrations })
	connectAgent = (*Model).connectInstalled
}

// installKey is an installation on the server of a client.
type installKey struct {
	on *client.Client
	id string
}

// integrationAgents are the agents on the machine, then the missing ones, each once.
func integrationAgents(p *settingsPage) []settingsItem {
	var found, missing []settingsItem
	listed := map[string]bool{}
	for _, a := range p.agents {
		listed[a.ID] = true
		it := integrationItem(a)
		if in, ok := p.install.agent(a.ID); ok && !a.Found() && !in.Found {
			missing = append(missing, p.missingItem(in, it))
		} else {
			found = append(found, it)
		}
	}
	if p.install.list != nil {
		for _, in := range p.install.list.Agents {
			switch {
			case listed[in.ID]:
			case in.Found:
				found = append(found, settingsItem{label: clean(in.Name, false), state: "found", hint: noIntegration})
			default:
				missing = append(missing, p.missingItem(in, settingsItem{label: clean(in.Name, false)}))
			}
		}
	}
	if len(missing) == 0 {
		return found
	}
	return append(append(found, settingsItem{label: notInstalledHead, head: true}), missing...)
}

// missingItem completes it, which keeps the actions of an integration that was left behind.
func (p *settingsPage) missingItem(in api.AgentInstall, it settingsItem) settingsItem {
	if len(it.controls) == 0 {
		it.state = "not installed"
	}
	run := in.Run
	can := installable(in, p.install.list.Node)
	switch {
	case run != nil && run.Running:
		it.hint = "Installing in its own tab."
		return it
	case p.install.then == in.ID && p.install.download != nil && p.install.download.Running:
		it.hint = downloading(p.install.download, p.install.list.Node)
		return it
	case !can:
		why := clean(in.Blocked, false)
		if why == "" {
			why = "the command cannot be shown"
		}
		it.hint = strings.ToUpper(why[:1]) + why[1:] + ". Guide: " + clean(in.Guide, false)
		return it
	case run != nil && run.Problem != "":
		it.hint = "The last installation failed: " + clean(run.Problem, false)
	case in.NeedsNode:
		it.hint = "It needs Node.js, which Crew can download first."
	}
	it.controls = append(it.controls, settingsControl{label: installAgent,
		run: func(m *Model, p *settingsPage) { m.askInstall(p, in) }})
	return it
}

// installable reports that the user can be asked about an installation. A command that would not show as it runs
// cannot be agreed to.
func installable(in api.AgentInstall, node *api.SentinelRelease) bool {
	if in.Command == "" {
		return in.NeedsNode && node != nil
	}
	return clean(in.Command, false) == in.Command
}

func (m *Model) loadIntegrationSection(p *settingsPage) {
	m.loadIntegrations(p)
	m.loadInstalls(p, nil)
}

// loadInstalls reads how the agents are installed and follows the installations that run. then runs after that.
func (m *Model) loadInstalls(p *settingsPage, then func()) {
	on := m.client.Client
	request(m, api.MethodAgentInstallList, nil, func(res api.AgentInstalls, err error) {
		switch {
		case refusedWith(err, api.CodeUnknownMethod): // an older server cannot install
			p.install.list = nil
		case err != nil:
			p.say(look.LevelCritical, "", clean(why(err), false))
		default:
			p.install.list = &res
			for _, a := range res.Agents {
				if a.Run != nil && a.Run.Running {
					m.followInstall(on, a.ID, a.Name)
				}
			}
			if then != nil {
				then()
			}
		}
		m.relayout()
	})
}

// askInstall shows exactly what would run and where. Without a yes nothing happens.
func (m *Model) askInstall(p *settingsPage, in api.AgentInstall) {
	p.note = ""
	name := clean(in.Name, false)
	if in.Command == "" {
		m.askNodeForInstall(p, in)
		return
	}
	lines := []string{
		"Crew runs this command in a new tab on " + clean(p.install.list.Machine, false) + ":", "",
		in.Command, "",
		"Source: " + clean(in.Source, false),
	}
	switch {
	case in.Root && in.Shell == "sh":
		lines = append(lines, "", "It runs with root rights. You type the password in the tab yourself.")
	case in.Root:
		lines = append(lines, "", "It needs administrator rights.")
	}
	d := &dialog{
		title: "Install " + name + "?", lines: lines, whole: true,
		buttons: []string{installConfirm, "Cancel"}, under: p,
		accept: func(m *Model) { m.runInstall(in) },
	}
	if m.elsewhere() {
		d.at = 1
	}
	m.show(d)
}

func (m *Model) askNodeForInstall(p *settingsPage, in api.AgentInstall) {
	r := p.install.list.Node
	if r == nil {
		return
	}
	need := clean(in.Name, false) + " needs Node"
	if in.MinVersion != "" {
		need += " " + clean(in.MinVersion, false) + " or newer"
	}
	m.askNodeDownload(p, r, need, func(m *Model) {
		p.install.then = in.ID
		m.startDownload(p, r.Version, false)
	})
}

// installAfterNode asks about the installation that waited for Node.
func (m *Model) installAfterNode(p *settingsPage, id, problem string) {
	p.install.download = nil
	if problem != "" {
		p.say(look.LevelCritical, "", clean(problem, false))
		m.loadInstalls(p, nil)
		return
	}
	m.loadInstalls(p, func() {
		in, ok := p.install.agent(id)
		if ok && !in.Found && in.Command != "" && m.pop == overlay(p) {
			m.askInstall(p, in)
		}
	})
}

// runInstall starts the command the user agreed to and shows its tab.
func (m *Model) runInstall(in api.AgentInstall) {
	on := m.client.Client
	m.closePopup()
	consent := api.AgentInstallConsent{ID: in.ID, Command: in.Command, Focus: true}
	on.ActFor(api.MethodAgentInstallRun, consent, decoded(func(run api.AgentInstallRun, err error) {
		if err != nil {
			m.toastInstall(notify.Toast{Level: notify.Failure, Title: "Installing " + in.Name + " failed", Body: why(err)})
			return
		}
		on.Ordered(func() {
			if m.client.Client == on {
				m.goToPane(run.Pane)
			}
		})
		m.followInstall(on, in.ID, in.Name)
	}))
}

// followInstall asks how an installation stands until it has ended, also with the settings closed. The server waits
// before it answers.
func (m *Model) followInstall(on *client.Client, id, name string) {
	key := installKey{on, id}
	if m.installs[key] {
		return
	}
	if m.installs == nil {
		m.installs = map[installKey]bool{}
	}
	m.installs[key] = true
	m.readInstall(key, name)
}

func (m *Model) readInstall(key installKey, name string) {
	key.on.Call(api.MethodAgentInstallRead, api.AgentInstallRef{ID: key.id},
		decoded(func(run api.AgentInstallRun, err error) {
			if err == nil && run.Running {
				m.readInstall(key, name)
				return
			}
			delete(m.installs, key)
			m.installEnded(key.on, name, run, err)
		}))
}

func (m *Model) installEnded(on *client.Client, name string, run api.AgentInstallRun, err error) {
	switch {
	case errors.Is(err, client.ErrClosed):
		return
	case err != nil:
		m.toastInstall(notify.Toast{Level: notify.Warning, Title: "Cannot follow the installation of " + name, Body: why(err)})
	case !run.Found:
		m.toastInstall(notify.Toast{Level: notify.Failure, Title: "Installing " + name + " failed", Body: run.Problem})
	default:
		done := notify.Toast{Kind: notify.Finished, Title: name + " is installed"}
		if run.Integration && m.client.Client == on && !m.offerIntegration(run.ID, name) {
			done.Body = "Connect it to Crew in Settings, Integrations."
		}
		m.toastInstall(done)
	}
	if p, ok := m.pop.(*settingsPage); ok && m.client.Client == on {
		m.loadIntegrationSection(p)
	}
}

func (m *Model) toastInstall(t notify.Toast) {
	m.alerts.toasts.Add(m.now(), t)
	m.tellDue()
	m.relayout()
}

// offerIntegration asks to connect the new agent, unless something else is in the way. It reports whether it did.
// The other answer is chosen at first, since the user may be typing in the terminal.
func (m *Model) offerIntegration(id, name string) bool {
	p, open := m.pop.(*settingsPage)
	if !(open && p.section == integrationsAt) && !m.free() {
		return false
	}
	m.show(&dialog{
		title: clean(name, false) + " is installed", lines: []string{"Connect it to Crew? " + integrationBenefit},
		buttons: []string{integrationConnect, "Not now"}, at: 1, under: m.pop,
		accept: func(m *Model) { connectAgent(m, api.Integration{ID: id, Name: name}) },
	})
	return true
}

func (m *Model) connectInstalled(a api.Integration) {
	m.openSettings()
	if p, ok := m.pop.(*settingsPage); ok {
		p.show(m, integrationsAt)
		m.askIntegration(p, a, integrationConnect, "Connect "+clean(a.Name, false)+" to Crew?", false)
	}
}
