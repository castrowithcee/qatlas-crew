package ui

import (
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// What the windows for permissions share: that of Linux and macOS and that of Windows.

// bitChoice are switches, one for each bit, of which some differ between the entries. Those stay as they are until
// somebody chooses.
type bitChoice struct {
	on, mixed uint32
	// inside takes in what the folders hold, where every bit may differ.
	inside bool
	chosen map[uint32]bool
}

// open reports that a bit stays as it is unless it is chosen: it differs between the entries, or may do so inside.
func (c *bitChoice) open(bit uint32) bool { return c.inside || c.mixed&bit != 0 }

func (c *bitChoice) bit(bit uint32) (on, stays bool) {
	if on, ok := c.chosen[bit]; ok {
		return on, false
	}
	return c.on&bit != 0, c.open(bit)
}

func (c *bitChoice) mark(bit uint32) string {
	switch on, stays := c.bit(bit); {
	case stays:
		return "▣"
	case on:
		return "■"
	}
	return "□"
}

// turn goes from what stays to on, off and back, and else between on and off.
func (c *bitChoice) turn(bit uint32) {
	if c.chosen == nil {
		c.chosen = map[uint32]bool{}
	}
	switch on, stays := c.bit(bit); {
	case stays || !on && !c.open(bit):
		c.chosen[bit] = true
	case on:
		c.chosen[bit] = false
	default:
		delete(c.chosen, bit)
	}
}

// changes are the bits that differ from the start.
func (c *bitChoice) changes() (set, clear uint32) {
	for bit, on := range c.chosen {
		switch {
		case !c.open(bit) && on == (c.on&bit != 0):
		case on:
			set |= bit
		default:
			clear |= bit
		}
	}
	return set, clear
}

// insideName takes a name out that nobody has typed once inside is on: it is that of the folder, not of what it holds.
func insideName(in *renaming, was string, inside bool) {
	switch text := in.String(); {
	case inside && text == clean(was, false):
		*in = field("")
	case !inside && text == "":
		*in = field(was)
	}
}

// chosenName is what was typed, "" to keep the present name.
func chosenName(in *renaming, was string, inside bool) string {
	name := strings.TrimSpace(in.String())
	if !inside && name == clean(was, false) {
		return ""
	}
	return name
}

// box is a switch with its label on a row of its own.
func (b *partBuild) box(key, mark, label string, act func()) {
	label = " " + mark + " " + label + " "
	b.button(formChip{key: key, label: label, style: look.Current().Button, act: act}, 0, min(b.m.method.StringWidth(label), b.width))
	b.y++
}

func (b *partBuild) insideBox(on bool, act func()) {
	mark := "□"
	if on {
		mark = "■"
	}
	b.box(permInside, mark, "Also everything inside", act)
}

// submission is a change on its way to the server.
type submission struct {
	busy    bool
	problem string // why it did not begin
}

// send closes the window win once do says that the change has begun.
func (s *submission) send(m *Model, win overlay, do func(done func(problem string) bool)) {
	s.busy, s.problem = true, ""
	do(func(problem string) bool {
		s.busy = false
		if m.pop != win {
			return false
		}
		if s.problem = problem; problem == "" {
			m.closePopup()
		}
		m.dirty = true
		m.relayout()
		return true
	})
}
