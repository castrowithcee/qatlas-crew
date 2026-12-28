package api

import "maps"

func init() { maps.Copy(fieldDocs, integrationDocs) }

var integrationDocs = map[string]string{
	"api.PaneReportAgent.pane":         "pane of the agent",
	"api.PaneReportAgent.source":       "integration that reports, qcrew:AGENT",
	"api.PaneReportAgent.agent_name":   "agent of the integration, such as claude",
	"api.PaneReportAgent.seq":          "number from 1 that grows with every report",
	"api.PaneReportAgent.session_id":   "id of the agent's session",
	"api.PaneReportAgent.session_path": "absolute path of the agent's session",
	"api.PaneReportAgent.start":        "why the session started, such as startup, clear or resume",
	"api.PaneReportAgent.state":        "working, blocked or idle",
	"api.PaneReportAgent.resume":       "program and arguments that continue the session, one per flag",

	"api.Integrations.integrations": "integrations of the server's machine",
	"api.Integration.id":            "integration, such as claude",
	"api.Integration.name":          "name of the agent",
	"api.Integration.state":         "installed, outdated, available or not found",
	"api.Integration.dir":           "settings folder of the agent, untrusted",
	"api.Integration.problem":       "why its files cannot be changed, untrusted",
	"api.Integration.missing":       "the agent is not on the machine, whatever the state",
	"api.IntegrationRef.id":         "integration, such as claude",
	"api.IntegrationPlan.id":        "integration, such as claude",
	"api.IntegrationPlan.remove":    "what removing changes, else installing or updating",
	"api.IntegrationFiles.files":    "files of the change",
	"api.IntegrationFile.path":      "file, untrusted",
	"api.IntegrationFile.action":    "create, modify or delete",
	"api.IntegrationFile.backup":    "folder that gets a copy of the file first, untrusted",
}
