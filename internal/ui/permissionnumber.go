package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	numberColumn = 13 // behind its label
	numberWidth  = 18
	numberWanted = "Type three digits from 0 to 7."
)

// numberField are the nine switches of a bitChoice as chmod takes them. Both follow each other.
type numberField struct {
	in      renaming
	seen    string // the text the switches were last set by
	problem string // why it cannot be applied
}

// show puts the switches into the field, which stays empty while one of them is open.
func (f *numberField) show(c *bitChoice) {
	mode, known := uint32(0), true
	for i := range 9 {
		on, stays := c.bit(bitAt(i))
		known = known && !stays
		if on {
			mode |= bitAt(i)
		}
	}
	text := ""
	if known {
		text = fmt.Sprintf("%03o", mode)
	}
	f.in, f.seen, f.problem = field(text), text, ""
}

// read sets the switches by what is typed: all nine, or none for an empty field where they started open.
func (f *numberField) read(c *bitChoice) {
	text := strings.TrimSpace(f.in.String())
	if text == f.seen {
		return
	}
	f.seen, f.problem = text, ""
	if text == "" {
		for i := range 9 {
			if c.open(bitAt(i)) {
				c.chosen = nil
				return
			}
		}
	}
	mode, problem := parseMode(text)
	if f.problem = problem; problem != "" {
		return
	}
	c.chosen = map[uint32]bool{}
	for i := range 9 {
		c.chosen[bitAt(i)] = mode&bitAt(i) != 0
	}
}

// parseMode reads three digits, also with a zero before them. The bits beyond 0777 are not to be set here.
func parseMode(text string) (mode uint32, problem string) {
	if len(text) == 4 {
		if text[0] != '0' {
			return 0, "Setuid, setgid and sticky stay as they are. Start with 0."
		}
		text = text[1:]
	}
	n, err := strconv.ParseUint(text, 8, 32)
	if len(text) != 3 || err != nil {
		return 0, numberWanted
	}
	return uint32(n), ""
}

func (f *numberField) build(b *partBuild) {
	b.spanAt(0, "As a number", look.Current().Quiet)
	b.input(permNumber, &f.in, numberColumn, min(numberWidth, b.width-numberColumn), fieldRows, permStays)
	b.y += fieldRows
	b.message("", formMessage{look.LevelWarning, f.problem})
}
