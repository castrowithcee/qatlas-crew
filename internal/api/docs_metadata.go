package api

import "maps"

func init() { maps.Copy(fieldDocs, metadataDocs) }

var metadataDocs = map[string]string{
	"api.PaneReportMetadata.pane":                "pane concerned",
	"api.PaneReportMetadata.source":              "who reports, up to 80 letters, digits, : . _ -",
	"api.PaneReportMetadata.agent_name":          "show title and labels only while this agent is in the pane",
	"api.PaneReportMetadata.applies_to_source":   "show title and labels only while the pane's session has this source",
	"api.PaneReportMetadata.title":               "title shown on the pane, up to 80 characters",
	"api.PaneReportMetadata.display_agent":       "name shown instead of the agent's, up to 80 characters",
	"api.PaneReportMetadata.state_labels":        "words for idle, working, blocked, done or unknown",
	"api.PaneReportMetadata.tokens":              "named values, up to 16 per report and 32 in all, null to remove one",
	"api.PaneReportMetadata.clear_title":         "remove the title of this source",
	"api.PaneReportMetadata.clear_display_agent": "remove the agent name of this source",
	"api.PaneReportMetadata.clear_state_labels":  "remove the state labels of this source",
	"api.PaneReportMetadata.seq":                 "order of the reports of a source, older ones are dropped",
	"api.PaneReportMetadata.ttl_ms":              "time to live of what is set, 1 to 86400000, forever if unset",

	"api.SpaceReportMetadata.space":  "space concerned",
	"api.SpaceReportMetadata.source": "who reports, up to 80 letters, digits, : . _ -",
	"api.SpaceReportMetadata.tokens": "named values, up to 16 per report and 32 in all, null to remove one",
	"api.SpaceReportMetadata.seq":    "order of the reports of a source, older ones are dropped",
	"api.SpaceReportMetadata.ttl_ms": "time to live of the values set, 1 to 86400000, forever if unset",

	"api.Reported.title":         "reported title, untrusted",
	"api.Reported.display_agent": "reported agent name, untrusted",
	"api.Reported.state_labels":  "reported words for agent states, untrusted",
	"api.Reported.tokens":        "reported named values, untrusted",
	"api.Pane.reported":          "what scripts say about the pane",
	"api.Pane.pass_right":        "the program gets the right mouse button instead of the menu",
	"api.State.space_tokens":     "named values scripts report for spaces, untrusted",
	"api.Event.tokens":           "with space.metadata the values of the space now",

	"api.SpaceMoveBlock.spaces": "spaces to move, in the order they get",
	"api.SpaceMoveBlock.before": "space they go in front of, the end if unset",

	"api.PaneInputSet.pane":        "pane concerned",
	"api.PaneInputSet.right_click": "menu or pane",

	"api.PaneClearAgent.pane":   "pane of the agent",
	"api.PaneClearAgent.source": "only if the report came from this source",
	"api.PaneClearAgent.seq":    "drop unless higher than the last number of the source",

	"api.PaneReleaseAgent.pane":       "pane of the agent",
	"api.PaneReleaseAgent.source":     "integration that reported, qcrew:AGENT",
	"api.PaneReleaseAgent.agent_name": "agent of the integration",
	"api.PaneReleaseAgent.seq":        "drop unless higher than the last number of the source",
}
