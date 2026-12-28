// The actions for panes are about the groups of the space. Their names stay those of config.yaml.

package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

var directionNames = map[state.Direction]string{
	state.Left: api.Left, state.Right: api.Right, state.Up: api.Up, state.Down: api.Down,
}

var directions = map[string]state.Direction{
	api.Left: state.Left, api.Right: state.Right, api.Up: state.Up, api.Down: state.Down,
}

func (m *Model) focusStack(id state.ID) {
	m.leaveView()
	if id != m.client.Stack() {
		m.client.Act(api.MethodStackFocus, api.Target{ID: id})
	}
}

func focusTowards(direction string) func(*Model) {
	return func(m *Model) {
		sp, _ := m.client.Tab()
		id, ok := sp.Neighbor(m.client.Stack(), directions[direction])
		switch {
		case m.viewWithKeys() != "":
			if direction == api.Left {
				m.leaveView()
			}
		case ok:
			m.focusStack(id)
		case direction == api.Right:
			m.enterDock()
		}
	}
}

func swapTowards(direction string) func(*Model) {
	return func(m *Model) {
		sp, _ := m.client.Tab()
		if id, ok := sp.Neighbor(m.client.Stack(), directions[direction]); ok {
			m.client.Act(api.MethodStackSwap, api.StackSwap{Stack: m.client.Stack(), With: id})
		}
	}
}

func stepGroup(by int) func(*Model) {
	return func(m *Model) {
		sp, _ := m.client.Tab()
		all := sp.Stacks()
		i := slices.IndexFunc(all, func(st state.Stack) bool { return st.ID == m.client.Stack() })
		if i >= 0 {
			m.focusStack(all[(i+by+len(all))%len(all)].ID)
		}
	}
}

// lastPane goes back to the group before, which from the second sidebar is the active one.
func (m *Model) lastPane() {
	if m.viewWithKeys() != "" {
		m.leaveView()
		return
	}
	m.client.Act(api.MethodStackFocusLast, nil)
}

// splitStack puts a new terminal in a group of its own beside stack.
func (m *Model) splitStack(stack state.ID, direction string) {
	m.client.Act(api.MethodStackSplit, api.StackSplit{Stack: stack, Direction: direction, Focus: true})
}

func splitTowards(direction string) func(*Model) {
	return func(m *Model) { m.splitStack(m.client.Stack(), direction) }
}

// zoom shows the active group alone, or all of them again.
func (m *Model) zoom() {
	if sp, _ := m.client.Tab(); len(sp.Stacks()) > 1 {
		m.client.Act(api.MethodStackZoom, api.StackZoom{Space: sp.ID})
	}
}

func (m *Model) evenGroups() {
	if sp, _ := m.client.Tab(); len(sp.Stacks()) > 1 {
		m.client.Act(api.MethodStackEven, api.StackEven{Stack: m.client.Stack()})
	}
}

// moveBeside puts a tab of a group into a new one next to that, and shows it.
func (m *Model) moveBeside(tab, stack state.ID, direction string) {
	m.client.Act(api.MethodStackSplitTab, api.StackSplitTab{Tab: tab, Stack: stack, Direction: direction})
	m.client.Ordered(func() { m.selectTab(tab) })
}
