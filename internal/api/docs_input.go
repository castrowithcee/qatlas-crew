package api

import "maps"

func init() { maps.Copy(fieldDocs, inputDocs) }

var inputDocs = map[string]string{
	"api.PaneKey.pane": "pane that gets the keys",
	"api.PaneKey.key":  "the key",
	"api.PaneKey.more": "keys that follow it as part of the same input",

	"api.Key.code":       "number of a named key, 0 for a character",
	"api.Key.rune":       "code point of the character",
	"api.Key.mods":       "modifier bits: shift 1, ctrl 2, alt 4, super 8, hyper 16, meta 32",
	"api.Key.action":     "0 press, 1 repeat, 2 release",
	"api.Key.repeat":     "grouped presses, 0 counts as 1",
	"api.Key.text":       "what the key typed on the user's layout",
	"api.Key.shifted":    "character with Shift",
	"api.Key.composing":  "a dead key",
	"api.Key.win32":      "record of a Windows console",
	"api.Key.from_bytes": "read from terminal input bytes",

	"api.Win32Key.virtual_key":   "virtual key code",
	"api.Win32Key.scan_code":     "scan code",
	"api.Win32Key.unicode":       "UTF-16 code unit",
	"api.Win32Key.control_state": "state of the control keys",

	"api.PaneMouse.pane":   "pane under the mouse",
	"api.PaneMouse.action": "0 press, 1 release, 2 motion",
	"api.PaneMouse.button": "0 none, 1 left, 2 middle, 3 right, 4 to 7 wheel up, down, left, right",
	"api.PaneMouse.mods":   "modifier bits",
	"api.PaneMouse.col":    "column from 0",
	"api.PaneMouse.row":    "row from 0",
	"api.PaneMouse.offset": "position within the cell, for programs that want pixels",

	"api.MouseOffset.x":    "pixels from the left of the cell",
	"api.MouseOffset.y":    "pixels from the top of the cell",
	"api.MouseOffset.cell": "size of the cell on the client's terminal",

	"api.MouseResult.route": "program, scrolled or client",

	"api.PanePaste.pane":           "pane to paste into",
	"api.PanePaste.text":           "text to paste",
	"api.PanePaste.need_bracketed": "refuse control characters unless the program takes bracketed pastes",
	"api.PanePaste.need_prompt":    "refuse unless the shell of the pane waits for a command",
	"api.PanePaste.path":           "the text is a path, quoted for the shell in front",
	"api.PathAt.pane":              "pane whose folder is meant",
	"api.FullPath.path":            "absolute path",

	"api.ClientFocus.focused": "the client's terminal has the keyboard focus",

	"api.PaneCopy.pane":            "pane in copy mode",
	"api.PaneCopy.do":              "start, stop, a cursor motion, select, select_lines, unselect, search or copy",
	"api.PaneCopy.text":            "what to search for, empty to end the search",
	"api.PaneCopy.backward":        "search towards older output",
	"api.CopyResult.text":          "the copied text",
	"api.CopyResult.found":         "whether the search found something",
	"api.CopyResult.index":         "number of the match gone to, from 1, oldest first",
	"api.CopyResult.total":         "number of matches counted",
	"api.CopyResult.more":          "there are more matches than were counted",
	"api.PaneScrollback.pane":      "pane whose output to edit",
	"api.PaneScrollback.focus":     "show the pane of the editor in the view",
	"api.ScrollbackEditing.pane":   "pane of the editor",
	"api.ScrollbackEditing.reason": "why no editor was started",
	"api.PaneScroll.pane":          "pane to scroll",
	"api.PaneScroll.lines":         "rows, positive towards older output",
	"api.PaneScrollTo.pane":        "pane to scroll",
	"api.PaneScrollTo.offset":      "rows above the end of the output",

	"api.PaneCell.pane": "pane",
	"api.PaneCell.col":  "column from 0",
	"api.PaneCell.row":  "row from 0",

	"api.PaneSelectBegin.lines": "select whole rows",
	"api.PaneSelectBegin.drag":  "keep it while its text changes",
	"api.PaneSelectWord.drag":   "keep it while its text changes and extend by words",
	"api.Selected.active":       "the pane has a visible selection",
	"api.SelectionText.text":    "selected text, untrusted",
	"api.Link.url":              "address at the cell, untrusted",
	"api.Link.spans":            "cells of an address written in the text",
	"api.LinkSpan.row":          "row of the screen",
	"api.LinkSpan.start":        "first column",
	"api.LinkSpan.end":          "last column",
}
