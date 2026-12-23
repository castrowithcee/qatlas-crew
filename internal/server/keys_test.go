package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

func TestAProgramWithAllKeyboardModesGetsPressAndRelease(t *testing.T) {
	_, _, c, term, pane := onePane(t)
	term.print(t, "\x1b[>31u")
	c.waitScreenStatus(pane, "all keys wanted", func(s proto.Status) bool { return s.AllKeys })
	for _, tc := range []struct {
		key            api.Key
		press, release string
	}{
		{api.Key{Rune: 'a', Text: "a"}, "\x1b[97;;97u", "\x1b[97;1:3u"},
		{api.Key{Code: api.KeyEnter}, "\x1b[13u", "\x1b[13;1:3u"},
		{api.Key{Code: api.KeyLeftShift, Mods: api.ModShift}, "\x1b[57441;2u", "\x1b[57441;2:3u"},
		{api.Key{Code: api.KeyRightShift, Mods: api.ModShift}, "\x1b[57447;2u", "\x1b[57447;2:3u"},
		{api.Key{Code: api.KeyLeftCtrl, Mods: api.ModCtrl}, "\x1b[57442;5u", "\x1b[57442;5:3u"},
		{api.Key{Code: api.KeyRightCtrl, Mods: api.ModCtrl}, "\x1b[57448;5u", "\x1b[57448;5:3u"},
		{api.Key{Code: api.KeyLeftAlt, Mods: api.ModAlt}, "\x1b[57443;3u", "\x1b[57443;3:3u"},
		{api.Key{Code: api.KeyRightAlt, Mods: api.ModAlt}, "\x1b[57449;3u", "\x1b[57449;3:3u"},
		{api.Key{Code: api.KeyLeftSuper, Mods: api.ModSuper}, "\x1b[57444;9u", "\x1b[57444;9:3u"},
		{api.Key{Code: api.KeyRightSuper, Mods: api.ModSuper}, "\x1b[57450;9u", "\x1b[57450;9:3u"},
	} {
		c.sends(term, tc.press, api.MethodPaneKey, api.PaneKey{Pane: pane, Key: tc.key})
		up := tc.key
		up.Action = api.KeyRelease
		c.sends(term, tc.release, api.MethodPaneKey, api.PaneKey{Pane: pane, Key: up})
	}
	term.print(t, "\x1b[<u")
	c.waitScreenStatus(pane, "all keys not wanted", func(s proto.Status) bool { return !s.AllKeys })
}
