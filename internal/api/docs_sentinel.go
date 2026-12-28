package api

import "maps"

func init() { maps.Copy(fieldDocs, sentinelDocs) }

var sentinelDocs = map[string]string{
	"api.Sentinel.enabled":            "the switch of the server's machine",
	"api.Sentinel.problem":            "why the switch cannot be read, untrusted",
	"api.Sentinel.node":               "Node.js that runs the check",
	"api.Sentinel.agents":             "agents that Sentinel can protect",
	"api.SentinelNode.path":           "program, untrusted",
	"api.SentinelNode.version":        "version it reports, untrusted",
	"api.SentinelNode.problem":        "why it cannot be used, untrusted",
	"api.SentinelNode.own":            "Crew downloaded it",
	"api.SentinelNode.release":        "Node.js that Crew can download",
	"api.SentinelNode.download":       "download that runs or failed last",
	"api.SentinelRelease.version":     "version",
	"api.SentinelRelease.url":         "address of the archive",
	"api.SentinelRelease.size":        "size of the download in bytes",
	"api.SentinelRelease.dir":         "folder it goes into, untrusted",
	"api.SentinelNodeConsent.version": "version the user agreed to download",
	"api.SentinelDownload.running":    "the download goes on",
	"api.SentinelDownload.done":       "bytes that have arrived",
	"api.SentinelDownload.total":      "bytes there are, -1 while unknown",
	"api.SentinelDownload.problem":    "why it failed, untrusted",
	"api.SentinelAgent.id":            "agent, such as claude",
	"api.SentinelAgent.name":          "name of the agent",
	"api.SentinelAgent.found":         "the agent is on the machine",
	"api.SentinelAgent.protected":     "Sentinel is on and checks the tool calls of this agent in Crew",
	"api.SentinelAgent.hook":          "installed, outdated or missing",
	"api.SentinelAgent.reason":        "why it is not protected, untrusted",
	"api.SentinelAgent.unknown":       "Crew cannot tell whether the agent runs its hook",
	"api.SentinelAgent.note":          "what to know about this agent, such as a trust step or a gap",
	"api.SentinelPlan.off":            "what switching off changes, else switching on",
}
