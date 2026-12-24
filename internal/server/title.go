// The window title of scripts follows herdr (src/server/headless.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const maxWindowTitle = 200 // characters

func init() {
	methods[api.MethodWindowTitleSet] = handle((*client).titleSet)
	methods[api.MethodWindowTitleClear] = handle((*client).titleClear)
}

func (c *client) titleSet(p api.WindowTitle) (any, error) {
	title := cleanTitle(p.Title)
	if title == "" {
		return nil, invalid("the title is empty")
	}
	return c.s.setWindowTitle(title, api.TitleSet)
}

func (c *client) titleClear(none) (any, error) {
	return c.s.setWindowTitle("", api.TitleCleared)
}

// setWindowTitle keeps the title for every client that looks at the session,
// also for later ones.
func (s *Server) setWindowTitle(title, done string) (any, error) {
	out := api.WindowTitleResult{Reason: api.TitleNoClient}
	err := s.update(launch{}, func() error {
		for c := range s.clients {
			if c.inFront() {
				out = api.WindowTitleResult{Changed: true, Reason: done}
			}
		}
		if s.windowTitle != title {
			s.windowTitle = title
			s.session.NoteWindowTitle()
		}
		return nil
	})
	return out, err
}

func cleanTitle(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	if r := []rune(s); len(r) > maxWindowTitle {
		s = string(r[:maxWindowTitle])
	}
	return strings.TrimSpace(s)
}
