// Package state is the pure session model: spaces, tabs, split panes, clients
// and change events. It knows no processes, files or clock.
package state

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ID is an opaque identifier. It never changes when an object moves, and it
// survives a restart because the counter is part of the saved session.
// Callers must not parse it. Use Short and Resolve for display and input.
type ID string

// ClientID names an attached client. The server chooses it.
type ClientID string

var (
	// ErrNotFound reports an unknown ID or short form.
	ErrNotFound = errors.New("not found")
	// ErrInvalid reports an argument or state the operation refuses.
	ErrInvalid = errors.New("invalid argument")
)

const (
	prefixSession = "se"
	prefixSpace   = "sp"
	prefixTab     = "tb"
	prefixPane    = "pn"
	prefixGroup   = "gr"
	prefixStack   = "st"
)

func (s *Session) newID(prefix string) ID {
	s.NextID++
	return ID(prefix + "_" + strconv.FormatUint(s.NextID, 36))
}

// idNumber returns the count that newID put into id.
func idNumber(id ID) (uint64, error) {
	_, number, _ := strings.Cut(string(id), "_")
	return strconv.ParseUint(number, 36, 64)
}

// eachShort calls fn for every space, stack, tab and pane with its short form:
// "w1" for a space, "w1:s1" for a stack, "w1:t2" for a tab and "w1:p3" for a
// pane. Tab and pane numbers count through all stacks of the space. Short forms shift when objects move or
// close and are for display and typing only.
func (s *Session) eachShort(fn func(id ID, short string) bool) {
	for i, sp := range s.Spaces {
		w := "w" + strconv.Itoa(i+1)
		if !fn(sp.ID, w) {
			return
		}
		for j, id := range sp.stackIDs() {
			if !fn(id, fmt.Sprintf("%s:s%d", w, j+1)) {
				return
			}
		}
		n := 0
		for j, t := range sp.Tabs {
			if !fn(t.ID, fmt.Sprintf("%s:t%d", w, j+1)) {
				return
			}
			for _, p := range t.Root.leaves() {
				n++
				if !fn(p.ID, fmt.Sprintf("%s:p%d", w, n)) {
					return
				}
			}
		}
	}
}

// Short returns the display form of id, or "" if id is unknown.
func (s *Session) Short(id ID) (short string) {
	s.eachShort(func(o ID, sh string) bool {
		if o == id {
			short = sh
		}
		return o != id
	})
	return short
}

// Resolve maps a short form or a full ID to the ID of an existing object.
func (s *Session) Resolve(in string) (ID, error) {
	in = strings.TrimSpace(in)
	var found ID
	s.eachShort(func(id ID, sh string) bool {
		if sh == in || string(id) == in {
			found = id
		}
		return found == ""
	})
	if found == "" {
		return "", fmt.Errorf("%w: %q", ErrNotFound, in)
	}
	return found, nil
}
