package api

import "maps"

func init() { maps.Copy(fieldDocs, agentDocs) }

const agentTargetDoc = "pane with an agent, by ID or short form, else name of the agent or pane, else agent id"

var agentDocs = map[string]string{
	"api.AgentTarget.target":      agentTargetDoc,
	"api.AgentRead.target":        agentTargetDoc,
	"api.AgentRead.source":        "visible, recent (default), recent-unwrapped or detection",
	"api.AgentRead.lines":         "only the last so many lines, at most 1000, 0 for the default",
	"api.AgentSendKeys.target":    agentTargetDoc,
	"api.AgentSendKeys.keys":      "keys to send, in order",
	"api.AgentWait.target":        agentTargetDoc,
	"api.AgentWait.until":         "statuses to wait for, by default idle, done and blocked",
	"api.AgentWait.timeout_ms":    "give up after this many milliseconds, 0 for none",
	"api.AgentInfo.pane":          "pane of the agent",
	"api.AgentInfo.short":         "short form of the pane",
	"api.AgentInfo.name":          "name of the pane, empty for none",
	"api.AgentInfo.agent":         "id of the agent, such as claude",
	"api.AgentInfo.status":        "blocked, done, working, idle or unknown",
	"api.AgentInfo.space":         "space of the pane",
	"api.AgentInfo.tab":           "tab of the pane",
	"api.AgentInfo.focused":       "the view has the pane focused",
	"api.AgentInfo.dir":           "directory of the program, untrusted",
	"api.AgentInfo.title":         "terminal title, untrusted",
	"api.AgentDetection.agent":    "id of the agent",
	"api.AgentDetection.state":    "blocked, working, idle or unknown",
	"api.AgentDetection.screen":   "screen the rules look at, untrusted",
	"api.AgentDetection.title":    "terminal title the rules look at, untrusted",
	"api.AgentDetection.progress": "progress text the rules look at, untrusted",
	"api.AgentDetection.skipped":  "why the screen does not decide, empty if it does",
	"api.Agents.agents":           "agents in the order of their panes",
}
