package ui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// cloning opens the window on a server whose clone job answers job, and types address.
func cloning(t *testing.T, width int, job any, address string) *fixture {
	t.Helper()
	f := startSide(t, width, 30, &Sidebar{Narrow: func() int { return 60 }}, onePane)
	f.server.Answer(api.MethodGitClone, answer(api.GitStarted{Job: "1"}))
	f.server.Answer(api.MethodGitJobRead, answer(job))
	f.model.do(actClone)
	f.settle()
	f.typeText(address)
	f.server.Requests()
	return f
}

func (f *fixture) enter() {
	f.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	f.settle()
}

func (f *fixture) cloneWindow() *cloneForm {
	f.t.Helper()
	form, ok := f.model.pop.(*cloneForm)
	if !ok {
		f.t.Fatalf("no clone window:\n%s", f.screen())
	}
	return form
}

func TestCloneAsksAndOpensTheSpace(t *testing.T) {
	f := cloning(t, 100, api.GitJob{Done: true, Space: "sp_9"}, "https://me@example.com/you/project.git")
	if got := f.cloneWindow().name.String(); got != "project" {
		t.Fatalf("name %q", got)
	}
	f.snapshot("clone")
	f.on("form:3")
	f.cloneWindow().dir = field("/repos")
	f.enter()
	got := f.requests()
	f.settle()
	want := `git.clone {"address":"https://example.com/you/project.git","dir":"/repos","name":"project"}`
	if len(got) == 0 {
		got = []string{""}
	}
	all := strings.Join(got, "\n")
	if !strings.Contains(all, want) || !strings.Contains(all, `space.select {"id":"sp_9"}`) {
		t.Errorf("sent\n%s", all)
	}
	if f.model.pop != nil || len(f.model.clones) != 0 {
		t.Errorf("window %v, clones %d", f.model.pop, len(f.model.clones))
	}
}

func TestCloneNameStaysOnceChanged(t *testing.T) {
	f := cloning(t, 100, nil, "https://example.com/a")
	for range cloneName {
		f.send(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	f.typeText("x")
	f.cloneWindow().focus = cloneAddress
	f.typeText("b")
	if got := f.cloneWindow().name.String(); got != "ax" {
		t.Errorf("name %q", got)
	}
}

func TestCloneRefusesAddresses(t *testing.T) {
	for address, say := range map[string]string{
		"http://example.com/tool":             "https://, ssh:// or user@host:path",
		"/srv/tool.git":                       "https://, ssh:// or user@host:path",
		"https://me:made-up@example.com/tool": "password",
		"http://me:made-up@example.com/tool":  "password",
	} {
		f := cloning(t, 100, nil, address)
		f.enter()
		form := f.cloneWindow()
		if !strings.Contains(form.note, say) || strings.Contains(form.note+form.address.String(), "made-up") {
			t.Errorf("%s: note %q, field %q", address, form.note, form.address.String())
		}
		if got := f.sent(api.MethodGitClone); len(got) != 0 {
			t.Errorf("%s: sent %q", address, got)
		}
	}
}

func TestCloneShowsTheRefusalOfTheServer(t *testing.T) {
	f := cloning(t, 100, nil, "https://example.com/tool")
	f.server.Answer(api.MethodGitClone, func(json.RawMessage) (any, string) { return `"tool" is there already`, api.CodeInvalid })
	f.enter()
	if got := f.cloneWindow().note; !strings.Contains(got, "is there already") {
		t.Errorf("note %q", got)
	}
}

func TestCloneWithoutLoginKeepsTheInputs(t *testing.T) {
	job := api.GitJob{Done: true, Failed: true, Login: true,
		Lines: []string{"fatal: could not read Username for the address: terminal prompts disabled\x1b[31m"}}
	for name, width := range map[string]int{"clone_login": 100, "clone_login_narrow": 46} {
		f := cloning(t, width, job, "https://example.com/tool")
		f.enter()
		f.snapshot(name)
		f.on("form:6") // Open terminal
		if f.model.pop != nil || !slices.ContainsFunc(f.requests(), func(r string) bool { return strings.HasPrefix(r, "tab.create") }) {
			t.Fatalf("no terminal was opened")
		}
		f.model.showClones()
		f.on("form:7") // Try again
		if got := f.cloneWindow(); got.login || got.address.String() != "https://example.com/tool" {
			t.Errorf("login %v, address %q", got.login, got.address.String())
		}
		f.on("form:5") // Cancel
		if len(f.model.clones) != 0 {
			t.Error("the failed clone stays")
		}
	}
}

// With --remote the machine that clones is the other one, also in what says why it could not.
func TestCloneNamesTheRemoteMachine(t *testing.T) {
	f := cloning(t, 100, api.GitJob{Done: true, Failed: true, Login: true}, "https://example.com/tool")
	f.model.side.Host = "build"
	for _, want := range []string{"On machine, with its Git login", "Git on build could not log in"} {
		if screen := f.screen(); !strings.Contains(screen, want) || strings.Contains(screen, "this machine") {
			t.Errorf("want %q, no \"this machine\":\n%s", want, screen)
		}
		f.enter()
	}
}

func TestCloneRunsBehindAndCancels(t *testing.T) {
	for name, width := range map[string]int{"clone_running": 100, "clone_narrow": 46} {
		f := cloning(t, width, clienttest.Silent, "https://example.com/tool")
		if width < 60 {
			f.snapshot(name)
		}
		f.enter()
		if f.model.pop != nil || f.model.cloneLabel() != "Cloning tool" {
			t.Fatalf("window %v, status %q", f.model.pop, f.model.cloneLabel())
		}
		if width >= 60 {
			f.snapshot(name)
			f.on("status:clone")
		} else {
			f.model.showClones()
		}
		f.settle()
		f.clickText("Cancel clone")
		if got := f.sent(api.MethodGitJobCancel); !slices.Equal(got, []string{`{"job":"1"}`}) {
			t.Errorf("cancel sent %q", got)
		}
	}
}

func TestCloneFromTheWindowOfANewSpace(t *testing.T) {
	f := start(t, 100, 30, onePane)
	f.model.do(actNewSpace)
	f.settle()
	f.on("pickclone")
	f.cloneWindow()
}

func TestCloneOnAnOlderServer(t *testing.T) {
	f := startSide(t, 100, 30, &Sidebar{Narrow: func() int { return 0 }}, onePane, proto.CapGitClone)
	f.model.do(actClone)
	f.settle()
	f.typeText("https://example.com/tool")
	f.server.Requests()
	f.enter()
	if got := f.sent(api.MethodGitClone); len(got) != 0 {
		t.Errorf("sent %q", got)
	}
	f.snapshot("clone_outdated")
	f.on("form:100")
	if d, ok := f.model.pop.(*dialog); !ok || d.title != outdatedTitle {
		t.Errorf("no update offered:\n%s", f.screen())
	}
}

// runningClone is a fixture on a server on which a clone runs since before the client connected.
func runningClone(t *testing.T, job any, lacks ...string) *fixture {
	t.Helper()
	f := startSide(t, 100, 30, &Sidebar{Narrow: func() int { return 0 }}, onePane, lacks...)
	f.server.Answer(api.MethodGitClones, answer(api.GitClones{Clones: []api.GitCloneRun{
		{Job: "7", Address: "https://example.com/tool", Dir: "/repos", Name: "tool"}}}))
	f.server.Answer(api.MethodGitJobRead, answer(job))
	clear(f.model.machine.clonesAsked) // as after a new connection
	f.send(tea.WindowSizeMsg{Width: 100, Height: 30})
	f.settle()
	return f
}

func TestCloneThatRunsShowsAfterConnecting(t *testing.T) {
	f := runningClone(t, clienttest.Silent)
	f.send(tea.WindowSizeMsg{Width: 100, Height: 30})
	f.settle()
	if len(f.model.clones) != 1 || f.model.cloneLabel() != "Cloning tool" {
		t.Fatalf("clones %d, status %q", len(f.model.clones), f.model.cloneLabel())
	}
	f.on("status:clone")
	f.clickText("Cancel clone")
	if got := f.sent(api.MethodGitJobCancel); !slices.Equal(got, []string{`{"job":"7"}`}) {
		t.Errorf("cancel sent %q", got)
	}
}

func TestCloneThatEndsAfterConnectingDoesNotMove(t *testing.T) {
	f := runningClone(t, api.GitJob{Done: true, Space: "sp_9"})
	if len(f.model.clones) != 0 || slices.ContainsFunc(f.requests(), func(r string) bool { return strings.HasPrefix(r, "space.select") }) {
		t.Errorf("clones %d, or the view moved", len(f.model.clones))
	}
}

func TestCloneListReplacesEarlierConnections(t *testing.T) {
	f := runningClone(t, clienttest.Silent)
	old := &cloneJob{form: &cloneForm{}, id: "7", name: "tool", failed: true, lost: true}
	elsewhere := &cloneJob{form: &cloneForm{machine: "other"}, id: "7", name: "far"}
	f.model.clones = append(f.model.clones, old, elsewhere)
	f.model.adoptClones("", f.model.client.Client, []api.GitCloneRun{{Job: "7", Name: "tool"}})
	if got := f.model.clones; len(got) != 2 || got[0].name != "tool" || got[1] != elsewhere {
		t.Errorf("clones %v", got)
	}
}

func TestCloneOnAServerThatCannotListThem(t *testing.T) {
	f := runningClone(t, clienttest.Silent, proto.CapGitClones)
	if len(f.model.clones) != 0 || len(f.sent(api.MethodGitClones)) != 0 {
		t.Errorf("clones %d", len(f.model.clones))
	}
}
