package git

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// The reasons Fetch, Pull and Push know.
var (
	// ErrRejected means that the remote has commits the pushed branch lacks.
	ErrRejected = errors.New("the remote has commits that are missing here")
	// ErrDiverged means that both sides have commits of their own and no setting says how to join them.
	ErrDiverged = errors.New("both sides have commits of their own")
	// ErrNoRemote is a repository without a remote, and ErrWhichRemote one with several and no choice between them.
	ErrNoRemote    = errors.New("the repository has no remote")
	ErrWhichRemote = errors.New("no setting says which remote is meant")
	// ErrNoUpstream is a branch that follows none.
	ErrNoUpstream = errors.New("the branch follows no remote branch")
	// ErrOtherName is a branch that follows one of another name. Pushing there may not be what the person wants.
	ErrOtherName = errors.New("the branch follows one with another name")
	// ErrMoved means that another branch is checked out by now.
	ErrMoved = errors.New("another branch is checked out")
)

// remoteNames are the names of all remotes.
func remoteNames(ctx context.Context, root string) ([]string, error) {
	out, err := run(ctx, root, nil, "remote")
	return strings.Fields(out), err
}

// Fetch brings what is new on every remote. The branches here stay as they are.
func Fetch(ctx context.Context, root string, r Report) error {
	names, err := remoteNames(ctx, root)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return ErrNoRemote
	}
	return act(ctx, root, r, nil, "fetch", "--all", "--progress")
}

// configured are what the configuration says about pulling and pushing. Names are as git writes them.
func configured(ctx context.Context, root string) (map[string]string, error) {
	// Without a match git ends with a code, so the one key that is always set by run stands in.
	out, err := run(ctx, root, nil, "config", "--null", "--get-regexp",
		`^(pull\.(rebase|ff)|branch\..*\.rebase|rebase\.autostash|push\.default|core\.hookspath)$`)
	if err != nil {
		return nil, err
	}
	all := map[string]string{}
	for _, one := range strings.Split(out, "\x00") {
		key, value, set := strings.Cut(one, "\n")
		if !set {
			value = "true"
		}
		all[key] = value
	}
	return all, nil
}

// way is where a branch comes from and goes to.
type way struct {
	// remote and ref are those the branch follows, and push is the remote it goes to where a setting names one.
	remote, ref, push string
}

// wayOf returns the way of branch, and ErrMoved where another one is checked out.
func wayOf(ctx context.Context, root, branch string) (way, error) {
	out, err := run(ctx, root, nil, "for-each-ref", "--format=%(HEAD)%00%(upstream:remotename)%00%(upstream:remoteref)%00%(push:remotename)", heads+branch)
	if err != nil {
		return way{}, err
	}
	f := strings.Split(strings.TrimSuffix(out, "\n"), "\x00")
	if len(f) != 4 || f[0] != "*" {
		return way{}, ErrMoved
	}
	return way{remote: f[1], ref: f[2], push: f[3]}, nil
}

// Pull brings the commits of the remote into branch, which has to be checked out. How it joins two sides that both have
// commits is up to the configuration; without a word there it changes nothing and returns ErrDiverged. The hooks run as
// in a shell.
func Pull(ctx context.Context, root, branch string, r Report) error {
	if err := validBranch(ctx, root, branch); err != nil {
		return err
	}
	w, err := wayOf(ctx, root, branch)
	if err != nil {
		return err
	}
	if w.remote == "" {
		return ErrNoUpstream
	}
	set, err := configured(ctx, root)
	if err != nil {
		return err
	}
	rebase, known := set["branch."+branch+".rebase"]
	if !known {
		rebase, known = set["pull.rebase"]
	}
	args := []string{"pull", "--progress"}
	_, ff := set["pull.ff"]
	undecided := !known && !ff
	if undecided {
		// Older versions of git would merge. The advice speaks of commands that nobody can type here.
		args = []string{"-c", "advice.diverging=false", "pull", "--progress", "--ff-only"}
	}
	err = act(ctx, root, r, nil, args...)
	var refused *Error
	if errors.As(err, &refused) {
		explainPull(ctx, root, r, refused, undecided, !isFalse(rebase) && isFalse(set["rebase.autostash"]))
	}
	return err
}

// explainPull adds to refused what git left out. undecided says that no setting says how to join two sides, and clean that
// git wanted a working tree without changes.
func explainPull(ctx context.Context, root string, r Report, refused *Error, undecided, clean bool) {
	work, err := Status(ctx, root)
	if err != nil {
		return
	}
	if undecided && refused.code == 128 && work.Ahead > 0 && work.Behind > 0 { // a fetch that fails ends with 1
		refused.Kind = ErrDiverged
	}
	if !clean || work.Detached {
		return
	}
	// Git refuses to rebase over changes before anything else, and names no file.
	for _, c := range work.Changes {
		if c.Untracked {
			continue
		}
		refused.Text += "\n\t" + c.Path
		if r.Say != nil {
			r.Say("\t" + c.Path)
		}
	}
}

// isFalse reports whether a setting that may be a truth value is off.
func isFalse(value string) bool {
	switch strings.ToLower(value) {
	case "", "false", "no", "off", "0":
		return true
	}
	return false
}

// Push brings the commits of branch to its remote, and never by force. A branch that follows none gets one of the same
// name there and follows it. Hooks run as in a shell.
func Push(ctx context.Context, root, branch string, r Report) error {
	if err := validBranch(ctx, root, branch); err != nil {
		return err
	}
	remote, ref, fresh, err := destination(ctx, root, branch)
	if err != nil {
		return err
	}
	// ErrRejected takes the place of the advice.
	args := []string{"-c", "advice.pushUpdateRejected=false", "push", "--porcelain", "--progress"}
	if fresh {
		args = append(args, "--set-upstream")
	}
	rejected := false
	// The full names leave no room for a setting that pushes more or by force.
	err = act(ctx, root, r, func(line string) {
		rejected = rejected || strings.HasPrefix(line, "!") && strings.Contains(line, "\t[rejected]")
	}, append(args, "--", remote, heads+branch+":"+ref)...)
	var refused *Error
	if rejected && errors.As(err, &refused) {
		refused.Kind = ErrRejected
	}
	return err
}

// destination is the remote and the branch there that branch goes to. fresh says that it follows none yet.
func destination(ctx context.Context, root, branch string) (remote, ref string, fresh bool, err error) {
	w, err := wayOf(ctx, root, branch)
	if err != nil {
		return "", "", false, err
	}
	same := heads + branch
	switch {
	case w.remote != "" && w.push != "" && w.push != w.remote:
		return w.push, same, false, nil
	case w.remote != "":
		set, err := configured(ctx, root)
		if how := set["push.default"]; err == nil && (w.remote == "." || w.ref != same && how != "upstream" && how != "tracking") {
			err = ErrOtherName
		}
		return w.remote, w.ref, false, err
	case w.push != "":
		return w.push, same, true, nil
	}
	remote, err = onlyRemote(ctx, root)
	return remote, same, true, err
}

// onlyRemote is the remote a branch goes to for which no setting names one.
func onlyRemote(ctx context.Context, root string) (string, error) {
	names, err := remoteNames(ctx, root)
	switch {
	case err != nil:
		return "", err
	case len(names) == 0:
		return "", ErrNoRemote
	case len(names) == 1:
		return names[0], nil
	case slices.Contains(names, "origin"):
		return "origin", nil
	}
	return "", ErrWhichRemote
}
