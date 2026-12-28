package api

import "maps"

func init() { maps.Copy(fieldDocs, sentinelDocs) }

var sentinelDocs = map[string]string{
	"api.Sentinel.enabled":        "the switch of the server's machine",
	"api.Sentinel.problem":        "why the switch cannot be read, untrusted",
	"api.Sentinel.node":           "Node.js that runs the check",
	"api.Sentinel.agents":         "agents that Sentinel can protect",
	"api.SentinelNode.path":       "program, untrusted",
	"api.SentinelNode.version":    "version it reports, untrusted",
	"api.SentinelNode.problem":    "why it cannot be used, untrusted",
	"api.SentinelAgent.id":        "agent, such as claude",
	"api.SentinelAgent.name":      "name of the agent",
	"api.SentinelAgent.found":     "the agent is on the machine",
	"api.SentinelAgent.protected": "Sentinel is on and checks the tool calls of this agent in Crew",
	"api.SentinelAgent.hook":      "installed, outdated or missing",
	"api.SentinelAgent.reason":    "why it is not protected, untrusted",
	"api.SentinelPlan.off":        "what switching off changes, else switching on",
}
