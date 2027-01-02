package server

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/codelimits"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
)

const (
	maxLimitFolder = 1000
	maxLimitReason = 500
	noLimitReason  = "No reason given"
)

func init() {
	methods[api.MethodOverviewLimits] = handle((*client).overviewLimits)
	methods[api.MethodOverviewSetLimits] = handle((*client).overviewSetLimits)
}

func (c *client) overviewLimits(at api.GitAt) (any, error) {
	return c.limitsLater(func(ctx context.Context) (any, error) {
		_, project := c.limitsProject(ctx, at)
		return c.s.readLimits(ctx, project), nil
	})
}

func (c *client) overviewSetLimits(p api.OverviewLimitsChange) (any, error) {
	return c.limitsLater(func(ctx context.Context) (any, error) {
		root, project := c.limitsProject(ctx, p.GitAt)
		if project == "" && (p.Project || p.Change == api.LimitsAllow || p.Change == api.LimitsDisallow) {
			return nil, invalid("there is no project here")
		}
		if err := c.s.changeLimits(ctx, root, project, p); err != nil {
			return nil, invalid("%s", cleanText(err.Error(), maxGitLine))
		}
		select {
		case c.s.largeNow <- struct{}{}:
		default:
		}
		return c.s.readLimits(ctx, project), nil
	})
}

func (c *client) limitsLater(fn func(context.Context) (any, error)) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		select {
		case <-c.s.quit:
			cancel()
		case <-ctx.Done():
		}
	}()
	return c.fileLater(ctx, cancel, fn)
}

// limitsProject is the repository at names and its project, both empty where there is none.
func (c *client) limitsProject(ctx context.Context, at api.GitAt) (root, project string) {
	root, err := c.largeRoot(ctx, at)
	if err != nil {
		return "", ""
	}
	project, err = codelimits.ProjectRoot(ctx, githost.Background, githost.Path(root))
	if err != nil {
		return "", ""
	}
	return root, project
}

func (s *Server) limitsFile() (*codelimits.Store, error) {
	if s.opts.LimitsFile == "" {
		return nil, invalid("there is no file with limits")
	}
	return codelimits.Open(s.opts.LimitsFile)
}

func (s *Server) readLimits(ctx context.Context, project string) api.OverviewLimits {
	out := api.OverviewLimits{Project: project}
	var cfg codelimits.Config
	file, err := s.limitsFile()
	if err == nil {
		cfg, err = file.Load(ctx)
	}
	if err != nil {
		out.Problem = cleanText(err.Error(), maxGitLine)
		return out
	}
	only := cfg.Projects[project]
	out.Show = true
	if on, ok := cfg.Switches[codelimits.Display]; ok {
		out.Show = on
	}
	if on, ok := only.Switches[codelimits.Display]; ok {
		out.ProjectShow = &on
	}
	out.Tell = cfg.For("").On(codelimits.NotifyAgents)
	if on, ok := only.Switches[codelimits.NotifyAgents]; ok {
		out.ProjectTell = &on
	}
	for _, r := range codelimits.Rules() {
		rule := api.OverviewLimitRule{Rule: string(r), Default: int(r.Default())}
		if l, ok := cfg.Limits[r]; ok {
			rule.All = new(int(l))
		}
		if l, ok := only.Limits[r]; ok {
			rule.Project = new(int(l))
		}
		out.Rules = append(out.Rules, rule)
	}
	out.Skip, out.ProjectSkip = allSkip(cfg), only.Skip
	out.Allowed = allowed(only.Exceptions)
	return out
}

func allSkip(cfg codelimits.Config) []string {
	if cfg.Skip == nil {
		return codelimits.DefaultSkip()
	}
	return cfg.Skip
}

// allowed are the exceptions by file and function.
func allowed(list []codelimits.Exception) (out []api.OverviewAllowed) {
	for _, e := range list {
		i := slices.IndexFunc(out, func(a api.OverviewAllowed) bool { return a.Path == e.Path && a.Function == e.Function })
		if i < 0 {
			i = len(out)
			out = append(out, api.OverviewAllowed{Path: e.Path, Function: e.Function, Reason: e.Reason})
		}
		out[i].Limits = append(out[i].Limits, api.OverviewAllowedLimit{Rule: string(e.Rule), Value: int(e.Limit)})
	}
	return out
}

// changeLimits makes one change. The kit checks rules, values and paths and never writes over a file it cannot read.
func (s *Server) changeLimits(ctx context.Context, root, project string, p api.OverviewLimitsChange) error {
	file, err := s.limitsFile()
	if err != nil {
		return err
	}
	level := ""
	if p.Project {
		level = project
	}
	switch p.Change {
	case api.LimitsSet:
		if len(p.Rules) != 1 || p.Value == nil {
			return invalid("set takes one rule and a value")
		}
		return file.SetLimit(ctx, level, codelimits.Rule(p.Rules[0]), codelimits.Limit(*p.Value))
	case api.LimitsReset:
		for _, r := range p.Rules {
			if err := file.ResetLimit(ctx, level, codelimits.Rule(r)); err != nil {
				return err
			}
		}
		return nil
	case api.LimitsShow:
		return changeSwitch(ctx, file, level, codelimits.Display, p.Show)
	case api.LimitsTell:
		return changeSwitch(ctx, file, level, codelimits.NotifyAgents, p.Tell)
	case api.LimitsSkipAdd, api.LimitsSkipRemove:
		return changeSkip(ctx, file, level, p.Folder, p.Change == api.LimitsSkipAdd)
	case api.LimitsAllow:
		return s.allowSize(ctx, file, root, project, p)
	case api.LimitsDisallow:
		return file.RemoveException(ctx, project, codelimits.Target{Path: p.Path, Function: p.Function}, "")
	}
	return invalid("unknown change")
}

// changeSwitch takes nil for what the level above says.
func changeSwitch(ctx context.Context, file *codelimits.Store, level string, name codelimits.Switch, on *bool) error {
	if on == nil {
		return file.ResetSwitch(ctx, level, name)
	}
	return file.SetSwitch(ctx, level, name, *on)
}

func changeSkip(ctx context.Context, file *codelimits.Store, level, folder string, add bool) error {
	if add {
		folder = strings.TrimSpace(folder)
		if len(folder) > maxLimitFolder || strings.ContainsFunc(folder, unicode.IsControl) {
			return invalid("the folder name is too long or has control characters")
		}
		folder = strings.TrimRight(folder, "/") + "/"
	}
	cfg, err := file.Load(ctx)
	if err != nil {
		return err
	}
	list := allSkip(cfg)
	if level != "" {
		list = cfg.Projects[level].Skip
	}
	list = slices.DeleteFunc(slices.Clone(list), func(f string) bool { return f == folder })
	if add {
		list = append(list, folder)
	}
	if level != "" && len(list) == 0 {
		return file.ResetSkip(ctx, level)
	}
	return file.SetSkip(ctx, level, list)
}

// allowSize lets a file or function stay as large as it is now, for the rules it is over.
func (s *Server) allowSize(ctx context.Context, file *codelimits.Store, root, project string, p api.OverviewLimitsChange) error {
	reason := cleanText(strings.TrimSpace(p.Reason), maxLimitReason)
	if reason == "" {
		reason = noLimitReason
	}
	state, err := s.largeLook(ctx, root, project)
	if err != nil {
		return err
	}
	if !state.limits.On(codelimits.Display) {
		return invalid("showing large files is switched off for this project")
	}
	result, err := s.largeMeasure(ctx, root, state)
	if err != nil {
		return gitError(err)
	}
	target := codelimits.Target{Path: p.Path, Function: p.Function}
	for _, f := range result.Files {
		if f.Path != p.Path {
			continue
		}
		for _, e := range state.limits.Evaluate(f.File) {
			if e.Function != p.Function {
				continue
			}
			for _, o := range e.Over {
				exception := codelimits.Exception{Target: target, Rule: o.Rule, Limit: codelimits.Limit(o.Value), Reason: reason}
				if err := file.SetException(ctx, project, exception); err != nil {
					return err
				}
			}
			return nil
		}
	}
	return invalid("nothing is over its limit there")
}
