package api

import "maps"

func init() { maps.Copy(fieldDocs, terminalDocs) }

var terminalDocs = map[string]string{
	"api.TerminalOpen.pane":     "pane to take over",
	"api.TerminalOpen.takeover": "take the pane from the client that has it",
	"api.TerminalOpen.cols":     "width of the terminal in character cells",
	"api.TerminalOpen.rows":     "height of the terminal in character cells",

	"api.TerminalInput.data": "bytes for the program, base64",

	"api.TerminalScroll.direction": "up or down",
	"api.TerminalScroll.lines":     "lines to scroll, at least 1",
	"api.TerminalScroll.source":    "wheel (default) or page_key",
	"api.TerminalScroll.col":       "column of the pointer",
	"api.TerminalScroll.row":       "row of the pointer",
	"api.TerminalScroll.mods":      "modifier bits: shift 1, ctrl 2, alt 4, super 8, hyper 16, meta 32",

	"api.TerminalMouse.action": "0 press, 1 release, 2 motion",
	"api.TerminalMouse.button": "0 none, 1 left, 2 middle, 3 right",
	"api.TerminalMouse.col":    "column of the pointer",
	"api.TerminalMouse.row":    "row of the pointer",
	"api.TerminalMouse.mods":   "modifier bits: shift 1, ctrl 2, alt 4, super 8, hyper 16, meta 32",

	"api.WindowTitle.title":         "title, without control characters, at most 200 characters",
	"api.WindowTitleResult.changed": "a client shows the change",
	"api.WindowTitleResult.reason":  "set, cleared or no_client",

	"api.State.window_title": "title a script set for the terminals of the clients, untrusted",
}
