package api

// MethodOverviewLimits reads the shared limits of long files as they hold on the machine of the server, and the values
// of the project of one of the repositories of git.repos. A server without proto.CapLargeLimits lacks it and
// MethodOverviewSetLimits.
const MethodOverviewLimits = "overview.limits" // GitAt, OverviewLimits

// MethodOverviewSetLimits makes one change to the shared limits and reads them again. The server picks the project of
// the repository and keeps nothing in it.
const MethodOverviewSetLimits = "overview.limits.set" // OverviewLimitsChange, OverviewLimits

// What OverviewLimitsChange.Change makes.
const (
	LimitsSet        = "set"         // the value of the one rule of Rules
	LimitsReset      = "reset"       // Rules take the value of the level above again
	LimitsShow       = "show"        // whether long files are shown
	LimitsTell       = "tell"        // whether an agent is told about them by itself, see proto.CapLargeTell
	LimitsSkipAdd    = "skip-add"    // leave Folder out
	LimitsSkipRemove = "skip-remove" // stop leaving Folder out
	LimitsAllow      = "allow"       // the file or function may stay as large as it is now
	LimitsDisallow   = "disallow"    // remove what allows it
)

// LimitOff is the value of a rule that does not check.
const LimitOff = -1

// OverviewLimitsChange is one change of the shared limits.
type OverviewLimitsChange struct {
	GitAt
	Change string `json:"change"`
	// Project changes the values of the project and not those for all projects.
	Project  bool     `json:"project,omitempty"`
	Rules    []string `json:"rules,omitempty"`
	Value    *int     `json:"value,omitempty"`
	Show     *bool    `json:"show,omitempty"` // left out: as the level above
	Tell     *bool    `json:"tell,omitempty"` // like Show
	Folder   string   `json:"folder,omitempty"`
	Path     string   `json:"path,omitempty"`
	Function string   `json:"function,omitempty"`
	Reason   string   `json:"reason,omitempty"`
}

// OverviewLimits are the shared limits. Paths, names and reasons are untrusted.
type OverviewLimits struct {
	Project string `json:"project,omitempty"` // folder of the project, empty without one
	// Problem says why the file cannot be read. Nothing is changed then.
	Problem     string              `json:"problem,omitempty"`
	Show        bool                `json:"show,omitempty"` // for all projects
	ProjectShow *bool               `json:"project_show,omitempty"`
	Tell        bool                `json:"tell,omitempty"` // for all projects
	ProjectTell *bool               `json:"project_tell,omitempty"`
	Rules       []OverviewLimitRule `json:"rules,omitempty"`
	Skip        []string            `json:"skip,omitempty"` // for all projects
	ProjectSkip []string            `json:"project_skip,omitempty"`
	Allowed     []OverviewAllowed   `json:"allowed,omitempty"`
}

// OverviewLimitRule is the limit of one rule. A level without a value takes the one above, LimitOff is no limit.
type OverviewLimitRule struct {
	Rule    string `json:"rule"`
	Default int    `json:"default"`
	All     *int   `json:"all,omitempty"`
	Project *int   `json:"project,omitempty"`
}

// OverviewAllowed is a file or function of the project with limits of its own.
type OverviewAllowed struct {
	Path     string                 `json:"path"`
	Function string                 `json:"function,omitempty"`
	Reason   string                 `json:"reason"`
	Limits   []OverviewAllowedLimit `json:"limits"`
}

// OverviewAllowedLimit is the limit up to which a rule lets it be, LimitOff for any size.
type OverviewAllowedLimit struct {
	Rule  string `json:"rule"`
	Value int    `json:"value"`
}

// EventLargeTold tells every attached client that the server has sent the agent in Event.Pane the list of the files and
// functions that have become too long while it worked. Event.Told says more.
const EventLargeTold = "client.told"

// LargeTold is a message that an agent got from the server by itself.
type LargeTold struct {
	Agent string `json:"agent"`
	// Files and Functions count what the message names.
	Files     int `json:"files,omitempty"`
	Functions int `json:"functions,omitempty"`
	// Unsent says that the message is in the input field of the agent but was not sent off.
	Unsent bool `json:"unsent,omitempty"`
}
