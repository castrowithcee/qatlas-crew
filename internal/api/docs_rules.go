package api

import "maps"

func init() { maps.Copy(fieldDocs, ruleDocs) }

var ruleDocs = map[string]string{
	"api.AgentRules.rules":  "rules of every agent, sorted by agent",
	"api.AgentRule.agent":   "id of the agent",
	"api.AgentRule.source":  "bundled, downloaded or override",
	"api.AgentRule.version": "version of the rule file",
	"api.AgentRule.path":    "file of the rules, empty for bundled ones",
	"api.AgentRule.warning": "why a file of the user is not used, untrusted",
}
