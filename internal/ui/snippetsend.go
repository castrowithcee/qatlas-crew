package ui

import (
	"encoding/json"
	"errors"
	"maps"
	"path"
	"time"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Scripts for a terminal on another machine: the server there says where they
// will lie, and gets them only once their call is to go into the pane.

// scriptLimit is how long the server there may take for all of them.
const scriptLimit = 30 * time.Second

// scriptWait is a snippet that waits for the server on another machine.
type scriptWait struct {
	use   snippetUse
	host  string
	typed bool // the program in front got input meanwhile
}

type scriptsLate struct{ wait *scriptWait }

func (l scriptsLate) fire(m *Model) {
	if m.scripts == l.wait {
		m.refuseScripts(l.wait.host + " does not answer")
	}
}

// awaitScripts begins to wait for u. It reports nil where another one waits.
func (m *Model) awaitScripts(u snippetUse) *scriptWait {
	if m.scripts != nil {
		m.hintRefused("Not possible: another script is still on its way to " + m.scripts.host)
		return nil
	}
	m.scripts = &scriptWait{use: u, host: m.side.Host}
	m.wait(scriptLimit, scriptsLate{m.scripts})
	return m.scripts
}

// refuseScripts ends the wait without a word in the pane.
func (m *Model) refuseScripts(why string) {
	m.scripts = nil
	m.hintRefused("Nothing was put in: " + why)
}

// dropScripts ends the wait as another machine is about to show.
func (m *Model) dropScripts() {
	if m.scripts != nil {
		m.refuseScripts("you left " + m.scripts.host)
	}
}

// noteTyped remembers that the program of a pane got input, which the call of
// a script on its way would be mixed with.
func (m *Model) noteTyped(pane state.ID) {
	if m.scripts != nil && m.scripts.use.pane == pane {
		m.scripts.typed = true
	}
}

// takesScripts is why no script can go to the machine that shows, nil if it can.
func (m *Model) takesScripts(system string) error {
	switch {
	case !m.client.TakesScripts():
		return errors.New("Crew on " + m.side.Host + " is too old to take scripts, update it there")
	case system == "":
		return errors.New("Crew does not know how to run scripts on the system of " + m.side.Host)
	}
	return nil
}

// scriptTexts reads the scripts that u runs, as they were when it was chosen.
func (m *Model) scriptTexts(u snippetUse) ([]snippetlist.ScriptText, bool) {
	texts, err := u.list.Scripts(u.listed)
	switch {
	case errors.Is(err, snippets.ErrChanged) && u.prompt == nil:
		m.listSnippets(m.readSnippets(u.pane), u.key)
		m.informOver(m.pop, "Nothing put in", "The snippet changed meanwhile and was read again.")
	case errors.Is(err, snippets.ErrChanged):
		m.hintRefused("Nothing was put in: the script changed meanwhile, choose it again")
	case err != nil:
		m.hintRefused("Nothing was put in: " + err.Error())
	}
	return texts, err == nil
}

// placeScripts goes on with u once it says where its scripts lie on the machine
// of the terminal. Nothing of them leaves this one yet.
func (m *Model) placeScripts(u snippetUse, then func(snippetUse)) {
	var err error
	if u.files, err = m.scriptFiles(u); err != nil {
		m.hintRefused("Not possible: " + err.Error())
		return
	}
	if !m.sendsScripts(u) {
		then(u)
		return
	}
	texts, ok := m.scriptTexts(u)
	if !ok {
		return
	}
	w := m.awaitScripts(u)
	if w == nil {
		return
	}
	m.client.Call(api.MethodScriptFolder, nil, func(res json.RawMessage, err error) {
		var folder api.ScriptFolder
		if err == nil {
			err = json.Unmarshal(res, &folder)
		}
		switch {
		case m.scripts != w:
			return
		case err != nil:
			m.refuseScripts(reasonOf(err))
			return
		case !api.PlainPath(folder.Path):
			m.refuseScripts(badPathText)
			return
		case w.typed || m.pop != nil:
			m.refuseScripts("you went on meanwhile")
			return
		}
		m.scripts = nil
		between := "/"
		if u.system == snippets.OSWindows {
			between = `\`
		}
		u.files = map[string]string{}
		for _, t := range texts {
			u.files[t.Path] = folder.Path + between + api.ScriptFile(path.Base(t.Path), t.Content)
		}
		then(u)
	})
}

// sendsScripts reports whether u runs scripts on another machine.
func (m *Model) sendsScripts(u snippetUse) bool { return m.side.Host != "" && len(u.scripts()) > 0 }

// withScripts calls then with the line of u once its scripts lie on the machine
// of the terminal, unless that is no longer what the user looks at.
func (m *Model) withScripts(u snippetUse, line string, then func(snippetUse, string)) {
	if !m.sendsScripts(u) {
		then(u, line)
		return
	}
	if why := m.unfit(u, line); why != "" {
		m.hintRefused(why)
		return
	}
	texts, ok := m.scriptTexts(u)
	if !ok {
		return
	}
	u.files = maps.Clone(u.files)
	w := m.awaitScripts(u)
	if w == nil {
		return
	}
	if u.prompt == nil {
		m.toTerminal()
		m.focusPane(u.pane)
	}
	m.hintSay("Taking the script to " + w.host)
	m.sendScripts(w, texts, then)
}

func (m *Model) sendScripts(w *scriptWait, texts []snippetlist.ScriptText, then func(snippetUse, string)) {
	if len(texts) == 0 {
		u, why := w.use, m.strayed(w)
		if why == "" {
			var line string
			if line, why = m.snippetLineNow(u); why == "" {
				m.scripts = nil
				then(u, line)
				return
			}
		}
		m.refuseScripts(why)
		return
	}
	next := texts[0]
	m.client.KeepScript(path.Base(next.Path), next.Content, func(file string, err error) {
		switch {
		case m.scripts != w:
		case err != nil:
			m.refuseScripts(reasonOf(err))
		case !api.PlainPath(file):
			m.refuseScripts(badPathText)
		default:
			w.use.files[next.Path] = file // as the server has it, whatever this side worked out
			m.sendScripts(w, texts[1:], then)
		}
	})
}

// strayed is why the line no longer belongs where it was to go, "" if it does.
func (m *Model) strayed(w *scriptWait) string {
	u := w.use
	now := m.client.Pane(u.pane).Program
	switch {
	case programKey(now) == "ssh":
		return "ssh runs in the terminal now"
	case u.prompt != nil: // the text goes to the editor
		return ""
	case w.typed:
		return "you typed in the terminal meanwhile"
	case now != u.program:
		return "another program runs in the terminal now"
	case m.client.Focused() != u.pane || m.areaHasKeys():
		return "you went to another place meanwhile"
	}
	return ""
}
