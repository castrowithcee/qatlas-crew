package api

import "maps"

func init() { maps.Copy(fieldDocs, clientDocs) }

var clientDocs = map[string]string{
	"api.Size.cols":      "width in character cells",
	"api.Size.rows":      "height in character cells",
	"api.Size.cell":      "size of a character cell in pixels",
	"api.Size.one_tab":   "the client shows only the active tab of the active stack",
	"state.Pane.over":    "set while the pane lies over its tab: what comes back when it closes",
	"state.Cover.focus":  "pane that had the focus",
	"state.Cover.zoomed": "pane that filled the tab",

	"state.Cell.width":  "width in pixels, 0 if unknown",
	"state.Cell.height": "height in pixels, 0 if unknown",

	"api.ClientAttach.env": "surroundings of the person at the client, unset to change nothing",

	"api.ClientEnv.ssh_auth_sock":   "socket of the SSH agent, used if the server finds a socket of this user there",
	"api.ClientEnv.display":         "DISPLAY for new panes, removed from them if empty",
	"api.ClientEnv.wayland_display": "WAYLAND_DISPLAY for new panes, removed from them if empty",
}
