package ui

import (
	"fmt"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
)

// sharedNamed is how many folders the question for them names.
const sharedNamed = 5

// askForSudo has the user asked before a change with sudo, on any machine, goes through a folder where others may write.
func (m *Model) askForSudo() {
	for _, one := range m.machines() {
		if c := one.Client; c != nil && c.Sudo.Confirm == nil {
			c.Sudo.Confirm = func(q api.SudoShared, answer func(bool)) { m.askShared(c, q, answer) }
		}
	}
}

func (m *Model) askShared(c *client.Client, q api.SudoShared, answer func(yes bool)) {
	if m.side.SudoAskShared != nil && !m.side.SudoAskShared() {
		answer(true)
		return
	}
	lines := []string{"Others may write in a folder on the way:"}
	if q.Total > 1 {
		lines[0] = fmt.Sprintf("Others may write in %d folders on the way:", q.Total)
	}
	shown := q.Folders[:min(len(q.Folders), sharedNamed)]
	for _, f := range shown {
		lines = append(lines, f.Path+": "+sharedWhy(f))
	}
	if more := q.Total - len(shown); more > 0 {
		lines = append(lines, fmt.Sprintf("and %d more", more))
	}
	one, _ := m.undoMachine(c)
	m.askSecret(m.placeName(&machineView{one, c}), secretQuestion{
		title: "Use sudo in a shared folder?", accept: "Go on", noInput: true, refuses: true,
		lines:  append(lines, "They could put a link there, so that sudo changes something else. Asked once while sudo is open."),
		answer: func([]byte) { answer(true) }, cancel: func() { answer(false) },
		lost: func() bool { _, live := m.undoMachine(c); return !live },
	})
}

func sharedWhy(f api.SharedFolder) string {
	switch f.Reason {
	case api.SharedOwner:
		return "it belongs to " + f.Name
	case api.SharedEveryone:
		return "everyone may write there"
	case api.SharedGroup:
		return "the group " + f.Name + " may write there"
	case api.SharedEntry:
		return "others may write there, and the entry belongs to " + f.Name
	}
	return "nobody knows who may write there"
}
