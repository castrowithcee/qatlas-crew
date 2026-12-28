package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

// provided reports whether a source is one that Qatlas provides, whatever it is called here. Crew never writes there,
// also not for a person who may.
func provided(e snippetsync.Entry) bool {
	return slices.ContainsFunc(providedSources, func(p snippetsource.Provided) bool {
		return !e.Own && strings.EqualFold(e.Name, p.Name) || sameRepository(e.Address, p.Address)
	})
}

// sameRepository compares two addresses without the way they are reached.
func sameRepository(a, b string) bool {
	plain := func(address string) string {
		address = strings.ToLower(address)
		if _, rest, ok := strings.Cut(address, "://"); ok {
			address = rest
		} else {
			address = strings.Replace(address, ":", "/", 1) // git@host:path
		}
		host, path, _ := strings.Cut(address, "/")
		host = host[strings.LastIndex(host, "@")+1:]
		host, _, _ = strings.Cut(host, ":")
		return host + "/" + strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	}
	return a != "" && plain(a) == plain(b)
}

// providedFolder keeps the transfer from sending anything to a provided source. One with changes is not transferred,
// and as something may change during a transfer, Git itself refuses to push there.
type providedFolder struct{ snippetsource.Folder }

func (f providedFolder) entry(name string) (snippetsync.Entry, bool) {
	listed, err := f.Load()
	if err != nil {
		return snippetsync.Entry{}, false // the transfer says why
	}
	i := slices.IndexFunc(listed, func(e snippetsync.Entry) bool { return strings.EqualFold(e.Name, name) })
	if i < 0 {
		return snippetsync.Entry{}, false
	}
	return listed[i], provided(listed[i])
}

func (f providedFolder) State(ctx context.Context, name string) (snippetsync.State, error) {
	st, err := f.Folder.State(ctx, name)
	if err != nil {
		return st, err
	}
	if e, ok := f.entry(name); ok {
		if held := f.held(e, st); held != nil {
			st.Err = held
		}
	}
	return st, nil
}

func (f providedFolder) Sync(ctx context.Context, name string) error {
	if e, ok := f.entry(name); ok {
		st, err := f.Folder.State(ctx, name)
		if err != nil {
			return err
		}
		if held := f.held(e, st); held != nil {
			return held
		}
		if !errors.Is(st.Err, snippetsync.ErrNoGit) {
			if err := f.refusePush(ctx, e); err != nil {
				return err
			}
		}
	}
	return f.Folder.Sync(ctx, name)
}

// Connect is for the collection of the person, which would be sent.
func (f providedFolder) Connect(ctx context.Context, name, address string) error {
	if provided(snippetsync.Entry{Address: address}) {
		return errOwnThere
	}
	return f.Folder.Connect(ctx, name, address)
}

var errOwnThere = &snippetsource.Problem{Kind: snippetsource.ProblemProvided, Step: snippetsource.StepReadDetail,
	Detail: "This repository holds the snippets of Qatlas, where nothing is sent. Connect one of your own, and turn " +
		"qatlas on to use these."}

// held says why a source is not transferred, or is nil.
func (f providedFolder) held(e snippetsync.Entry, st snippetsync.State) error {
	switch {
	case e.Own:
		return errOwnThere
	case !st.Pending && !(errors.Is(st.Err, snippetsync.ErrNoRepository) && f.holds(e.Name)):
		return nil
	}
	at := e.Name
	if source, err := f.Source(e.Name); err == nil {
		at = shortPath(source.Dir())
	}
	return &snippetsource.Problem{Kind: snippetsource.ProblemUnsent, Step: snippetsource.StepReadDetail,
		Detail: "Changes in " + at + " stay on this device, as nothing is sent to the snippets of Qatlas. Until they are " +
			"undone there, nothing new is fetched. To keep them, save them as snippets of your own first."}
}

func (f providedFolder) holds(name string) bool {
	source, err := f.Source(name)
	if err != nil {
		return false
	}
	c, err := source.Load()
	return err == nil && len(c.Snippets)+len(c.Scripts)+len(c.Problems) > 0
}

// refusePush leads every push from the repository of e to a transport that does not exist, which the kit takes for a
// remote that may only be read. It makes the repository if there is none, as the first transfer sends too.
func (f providedFolder) refusePush(ctx context.Context, e snippetsync.Entry) error {
	source, err := f.Source(e.Name)
	if err != nil {
		return err
	}
	dir := source.Dir()
	git := func(args ...string) error {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "GIT_") })
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %w: %s", args[0], err, out)
		}
		return nil
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); errors.Is(err, os.ErrNotExist) {
		if err := configfile.MkdirPrivate(dir); err != nil {
			return err
		}
		if err := git("-c", "init.defaultBranch=main", "-c", "init.defaultObjectFormat=sha1", "-c", "init.defaultRefFormat=files",
			"init", "--quiet", "--template="); err != nil {
			return err
		}
	}
	const key = "url.read-only::.pushInsteadOf"
	// The longest match counts: the address itself wins over a rule of the person for its server, and nothing matches
	// the stand-in the kit uses with a stored login.
	if err := git("config", "--local", "--replace-all", key, e.Address); err != nil {
		return err
	}
	return git("config", "--local", "--add", key, "")
}
