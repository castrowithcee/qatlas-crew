package agent

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallPlan(t *testing.T) {
	old, recent := NodeAt{Path: "/usr/bin/node", Version: "v18.0.0"}, NodeAt{Path: "/usr/bin/node", Version: "v22.19.0"}
	own := NodeAt{Path: filepath.Join("/tools", "bin", "node"), Version: "v26.0.0"}
	way := Way{Command: "npm install -g x", Shell: "sh", Package: "x", Runtime: "node", MinVersion: "22.19"}
	for name, test := range map[string]struct {
		m       Machine
		command string
		node    bool
	}{
		"the system first": {Machine{System: recent, NPM: true, Own: own}, way.Command, false},
		"one too old": {
			Machine{System: old, NPM: true, Own: own, Prefix: "/a b"},
			"export PATH='" + filepath.Dir(own.Path) + `':"$PATH" npm_config_prefix='/a b'; ` + way.Command, false,
		},
		"neither": {Machine{System: old, NPM: true}, "", true},
	} {
		p := way.Plan(test.m)
		if p.Command != test.command || p.NeedsNode != test.node || (p.Command == "") != (p.Blocked != "") {
			t.Errorf("%s: %+v", name, p)
		}
	}
	way.Shell = "powershell"
	p := way.Plan(Machine{GOOS: "windows", Own: own, Prefix: "p"})
	if !strings.HasSuffix(p.Command, "; npm.cmd install -g x") || !strings.HasPrefix(p.Command, "$env:Path = '") {
		t.Errorf("powershell: %q", p.Command)
	}
	if p := (Way{}).Plan(Machine{}); p.Blocked == "" {
		t.Error("no way is not blocked")
	}
}

func TestEveryAgentHasAName(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range c.Kinds() {
		if DisplayName(id) == id {
			t.Errorf("%s has no name", id)
		}
	}
}
