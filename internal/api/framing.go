package api

import "maps"

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.State.framing":      "how the server frames panes, unset for a border around each pane of a split",
		"state.Framing.borders":  "always to frame a lone pane too, off for no borders",
		"state.Framing.no_outer": "no borders along the outside of the terminals",
		"state.Framing.no_gaps":  "neighbors share one line instead of having one each",
	})
}
