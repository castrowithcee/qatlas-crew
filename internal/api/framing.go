package api

import "maps"

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.State.framing":     "how the server frames panes, unset for no borders",
		"state.Framing.borders": "always for a border around each pane",
	})
}
