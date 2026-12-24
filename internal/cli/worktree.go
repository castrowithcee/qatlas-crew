package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// treeSource are the flags that name the repository.
type treeSource struct{ space, cwd string }

func (s *treeSource) flags(cmd *cobra.Command) {
	cmd.Args = cobra.NoArgs
	cmd.Flags().StringVar(&s.space, "space", "", "space whose repository is meant (default that of this pane or in view)")
	cmd.Flags().StringVar(&s.cwd, "cwd", "", "folder in the repository, instead of --space")
}

func (s *treeSource) check(cmd *cobra.Command) error {
	if cmd.Flags().Changed("space") && cmd.Flags().Changed("cwd") {
		return cobracli.Syntax(errors.New("give either --space or --cwd"))
	}
	for _, name := range []string{"space", "cwd", "path"} {
		if f := cmd.Flags().Lookup(name); f != nil && f.Changed && f.Value.String() == "" {
			return cobracli.Syntax(fmt.Errorf("--%s is empty", name))
		}
	}
	return nil
}

// at turns the flags into the arguments that name the repository.
func (s *treeSource) at(l *link) (at api.GitAt, dir string, err error) {
	if s.cwd != "" {
		dir, err = l.path(s.cwd)
		return at, dir, err
	}
	v, err := l.state()
	if err != nil {
		return at, "", err
	}
	if s.space != "" {
		at.Space, err = v.place(s.space, l.session)
		return at, "", err
	}
	// Without a pane of the session the server takes the space in view.
	if pane := l.ownPane(); pane != "" {
		if sp, _, err := v.model.FindPane(pane); err == nil {
			at.Space = sp.ID
		}
	}
	return at, "", nil
}

// place is the ID of a space or worktree group that in means.
func (v view) place(in, session string) (state.ID, error) {
	id, err := v.model.Resolve(in)
	if err != nil {
		id = state.ID(in)
	}
	if _, _, err := v.model.FindPlace(id); err != nil {
		return "", fmt.Errorf("no space %q in session %q", visible(in, ""), session)
	}
	return id, nil
}

// callerPath is the path as the caller means it, absolute and with "~" for the home folder.
func callerPath(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, strings.TrimPrefix(path, "~"))
	}
	return filepath.Abs(path)
}

// inSession runs fn with a connection to the session.
func (c *control) inSession(fn func(*link) error) error {
	l, err := c.open()
	if err != nil {
		return err
	}
	defer l.close()
	return fn(l)
}

func (c *control) worktreeList(m api.Method, cmd *cobra.Command) {
	var src treeSource
	src.flags(cmd)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if err := src.check(cmd); err != nil {
			return err
		}
		return c.inSession(func(l *link) error {
			at, dir, err := src.at(l)
			if err != nil {
				return err
			}
			var trees api.GitWorktrees
			if err := l.call(m.Name, api.WorktreesRead{GitAt: at, Dir: dir}, &trees); err != nil {
				return err
			}
			return c.write(worktreeRows(trees))
		})
	}
}

func worktreeRows(trees api.GitWorktrees) output.Collection {
	out := output.Collection{Columns: []string{
		"branch", "path", "main", "detached", "locked", "locked_by", "prunable", "space", "group"}}
	for _, w := range trees.Worktrees {
		out.Rows = append(out.Rows, output.Row{"branch": w.Branch, "path": w.Path, "main": w.Main,
			"detached": w.Detached, "locked": w.Locked, "locked_by": w.LockedBy, "prunable": w.Prunable,
			"space": string(w.Space), "group": string(w.Group)})
	}
	return out
}

// focusFlags adds --focus and --no-focus, of which the last one counts.
func focusFlags(cmd *cobra.Command, focus *bool) {
	cmd.Flags().BoolVar(focus, "focus", false, "show the worktree in the view")
	cmd.Flags().BoolFunc("no-focus", "leave the view as it is (default)", func(string) error {
		*focus = false
		return nil
	})
}

// given refuses a flag that was given without a value.
func given(cmd *cobra.Command, name, value string) error {
	if cmd.Flags().Changed(name) && strings.TrimSpace(value) == "" {
		return fmt.Errorf("--%s is empty", name)
	}
	return nil
}

func (c *control) worktreeCreate(m api.Method, cmd *cobra.Command) {
	var src treeSource
	req := api.WorktreeCreate{Reuse: true}
	src.flags(cmd)
	f := cmd.Flags()
	f.StringVar(&req.Branch, "branch", "", "branch to check out or create (default a new name)")
	f.StringVar(&req.Base, "base", "", "commit a new branch starts at (default HEAD)")
	f.StringVar(&req.Path, "path", "", "folder of the worktree (default below the directory of the settings)")
	f.StringVar(&req.Label, "label", "", "name of the group (default the branch)")
	focusFlags(cmd, &req.Focus)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if err := src.check(cmd); err != nil {
			return err
		}
		req.Branch = strings.TrimSpace(req.Branch)
		if err := errors.Join(given(cmd, "branch", req.Branch), given(cmd, "label", req.Label)); err != nil {
			return err
		}
		return c.inSession(func(l *link) (err error) {
			if req.GitAt, req.Dir, err = src.at(l); err != nil {
				return err
			}
			if req.Path != "" {
				if req.Path, err = l.path(req.Path); err != nil {
					return err
				}
			}
			return c.opened(l, m.Name, req)
		})
	}
}

func (c *control) worktreeOpen(m api.Method, cmd *cobra.Command) {
	var src treeSource
	var req api.WorktreeOpen
	src.flags(cmd)
	f := cmd.Flags()
	f.StringVar(&req.Path, "path", "", "folder of the worktree, instead of --branch")
	f.StringVar(&req.Branch, "branch", "", "branch of the worktree, instead of --path")
	f.StringVar(&req.Label, "label", "", "new name of the group")
	focusFlags(cmd, &req.Focus)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if err := src.check(cmd); err != nil {
			return err
		}
		if f.Changed("path") == f.Changed("branch") {
			return cobracli.Syntax(errors.New("give one of --path and --branch"))
		}
		if err := errors.Join(given(cmd, "branch", req.Branch), given(cmd, "label", req.Label)); err != nil {
			return err
		}
		return c.inSession(func(l *link) (err error) {
			if req.GitAt, req.Dir, err = src.at(l); err != nil {
				return err
			}
			if req.Path != "" {
				if req.Path, err = l.path(req.Path); err != nil {
					return err
				}
			}
			return c.opened(l, m.Name, req)
		})
	}
}

// opened creates or opens a worktree and writes what became of it.
func (c *control) opened(l *link, method string, req any) error {
	var res api.WorktreeOpened
	if err := l.call(method, req, &res); err != nil {
		return err
	}
	err := c.writeOutcome(res, []output.Field{
		{Name: "status", Value: res.Status}, {Name: "path", Value: res.Path}, {Name: "branch", Value: res.Branch},
		{Name: "space", Value: string(res.Space)}, {Name: "group", Value: string(res.Group)},
		{Name: "tab", Value: string(res.Tab)}, {Name: "pane", Value: string(res.Pane)},
		{Name: "already_open", Value: res.AlreadyOpen},
		{Name: "output", Value: strings.Join(res.Output, "\n")}, {Name: "hint", Value: res.Hint},
	})
	return errors.Join(err, outcome(res.Status, res.Hint, res.Output))
}

// writeOutcome writes a result as it is in JSON and as its fields else.
func (c *control) writeOutcome(result any, fields []output.Field) error {
	if c.program.Format() == output.FormatJSON {
		return writeJSON(c.stdout, result)
	}
	return c.write(output.Object{Fields: fields})
}

// outcome is the error of an action that the server answered with a failure.
func outcome(status, hint string, said []string) error {
	if status != api.ActionFailed {
		return nil
	}
	return errors.New(visible(strings.TrimSpace(strings.Join(said, " ")+" "+hint), ""))
}

func (c *control) worktreeRemove(m api.Method, cmd *cobra.Command) {
	var space string
	var force bool
	cmd.Args = cobra.NoArgs
	cmd.Flags().StringVar(&space, "space", "", "worktree group to remove, see worktree list (required)")
	_ = cmd.MarkFlagRequired("space") // the flag exists
	cmd.Flags().BoolVar(&force, "force", false, "remove it although changes are lost or programs run")
	cmd.RunE = func(*cobra.Command, []string) error {
		return c.inSession(func(l *link) error {
			req, check, err := l.checkWorktree(space)
			if err != nil {
				return err
			}
			if lost := atStake(check); len(lost) > 0 && !force {
				return fmt.Errorf("nothing was removed, the worktree has %s; --force removes it and keeps the branch",
					visible(strings.Join(lost, "; "), ""))
			}
			req.Revision, req.Confirm = check.Revision, force
			var res api.WorktreeRemoved
			if err := l.call(m.Name, req, &res); err != nil {
				return err
			}
			err = c.writeOutcome(res, []output.Field{{Name: "status", Value: res.Status},
				{Name: "path", Value: req.Path}, {Name: "output", Value: strings.Join(res.Output, "\n")},
				{Name: "hint", Value: res.Hint}})
			return errors.Join(err, outcome(res.Status, res.Hint, res.Output))
		})
	}
}

// checkWorktree reads what removing the worktree of the group would end and lose.
func (l *link) checkWorktree(group string) (req api.WorktreeRemove, check api.WorktreeCheck, err error) {
	v, err := l.state()
	if err != nil {
		return req, check, err
	}
	id, err := v.place(group, l.session)
	if err != nil {
		return req, check, err
	}
	sp, g, err := v.model.FindPlace(id)
	if err != nil || g == nil {
		return req, check, fmt.Errorf("%q is not an open worktree, see 'qcrew worktree list'", visible(group, ""))
	}
	req.Space, req.Path = g.ID, g.Path
	// A folder that is gone names no repository, the space of the group still does.
	gone := false
	if l.machine == "" {
		_, err := os.Stat(g.Path)
		gone = errors.Is(err, fs.ErrNotExist)
	}
	read := func() error {
		return l.call(api.MethodGitWorktreeCheck, api.WorktreeAt{GitAt: req.GitAt, Path: req.Path}, &check)
	}
	if !gone {
		var refused *proto.Error
		if err = read(); err == nil || l.machine == "" || !errors.As(err, &refused) {
			return req, check, err
		}
	}
	req.Space = sp.ID
	return req, check, read()
}

// atStake names what removing the worktree would lose or end.
func atStake(check api.WorktreeCheck) (out []string) {
	if check.Modified+check.Added > 0 {
		out = append(out, fmt.Sprintf("%d changed and %d new files (%s)", check.Modified, check.Added,
			strings.Join(check.Files, ", ")))
	}
	if check.Detached {
		out = append(out, "a commit that may be on no branch")
	}
	if check.Submodules {
		out = append(out, "submodules")
	}
	for _, p := range check.Agents {
		out = append(out, fmt.Sprintf("agent %s running in pane %s", p.Name, p.Pane))
	}
	for _, p := range check.Programs {
		out = append(out, fmt.Sprintf("program %s running in pane %s", p.Name, p.Pane))
	}
	return out
}
