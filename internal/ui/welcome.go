package ui

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

const (
	welcomeTitle = "Welcome to Qatlas Crew"
	welcomeWidth = 76
)

// welcome greets the user at the first start, once the server has said which agents there are. It waits for the size
// of the terminal, which decides about the words.
func (m *Model) welcome() {
	greet := m.side.Welcome
	if greet == nil {
		return
	}
	m.side.Welcome = nil
	request(m, api.MethodIntegrationList, nil, func(res api.Integrations, err error) {
		if err != nil {
			res = api.Integrations{} // greet without the agents
		}
		if greet() {
			m.showWelcome(res.Integrations)
		}
	})
}

func (m *Model) showWelcome(found []api.Integration) {
	d := &dialog{title: welcomeTitle, width: welcomeWidth, lines: welcomeLines(m.narrow(), m.keymap(), m.barKey("help")),
		buttons: []string{"Start"}, picks: []func(*Model){func(*Model) {}}, under: m.pop}
	var names []string
	for _, a := range found {
		if a.State == api.IntegrationAvailable || a.State == api.IntegrationOutdated {
			names = append(names, outstand(clean(a.Name, false)))
		}
	}
	if len(names) > 0 {
		d.lines = append(d.lines, "", "Found on this machine: "+strings.Join(names, ", ")+". With an integration, Crew "+
			"knows exactly when they wait for you and continues them after a restart.")
		d.buttons = append(d.buttons, "Set up integrations")
		d.picks = append(d.picks, func(m *Model) {
			m.openSettings()
			if p, ok := m.pop.(*settingsPage); ok {
				p.show(m, slices.IndexFunc(settingsSections, func(s settingsSection) bool { return s.name == sectionIntegrations }))
			}
		})
	}
	d.buttons = append(d.buttons, "Settings")
	d.picks = append(d.picks, (*Model).openSettings)
	m.show(d)
}

// welcomeLines say the least one needs to know. help is the key after the prefix that lists all keys, "" for none.
func welcomeLines(narrow bool, keys *config.Keymap, help string) []string {
	prefix := keys.Prefixes[0]
	click := outstand("Click") + " anything you see. A right click opens a menu."
	if narrow {
		click = outstand("Tap") + " anything you see. A long press opens a menu."
	}
	shown := outstand(prefix) + " shows the most important keys"
	if help != "" {
		shown += ", " + outstand(prefix+" "+help) + " all of them"
	}
	return []string{click, shown + ".",
		outstand("Close the window") + " whenever you like. Your programs go on, and qcrew brings you back."}
}

func outstand(text string) string { return standOut + text + standOutEnd }
