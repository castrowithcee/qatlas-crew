package api

import "maps"

func init() { maps.Copy(fieldDocs, agentDriveDocs) }

var agentDriveDocs = map[string]string{
	"api.AgentInfo.agent_name":   "name of the agent, empty for none",
	"api.AgentRename.target":     agentTargetDoc,
	"api.AgentRename.name":       "new name, unique in the session, empty for none",
	"api.AgentStart.name":        "name of the new agent, unique in the session",
	"api.AgentStart.kind":        "agent to start, such as claude",
	"api.AgentStart.pane":        "pane whose shell waits for a command",
	"api.AgentStart.args":        "arguments of the agent",
	"api.AgentStart.timeout_ms":  "give up after this many milliseconds, 0 for 30 seconds, at most 300000",
	"api.AgentPrompt.target":     agentTargetDoc,
	"api.AgentPrompt.text":       "prompt to send",
	"api.AgentPrompt.wait":       "answer once the agent has reacted and reached a status",
	"api.AgentPrompt.until":      "statuses to wait for, by default idle, done and blocked",
	"api.AgentPrompt.timeout_ms": "stop waiting after this many milliseconds, 0 for no limit",
	"state.Pane.agent_name":      "name of the agent, empty for none",
}
