package server

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
)

func init() { methods[api.MethodFilesList] = handle((*client).filesList) }

var errSudoEnded = because{errSudoClosed, "sudo ended before everything was done"}

// fileChange is one request that changes files. It uses the rights of the server first, and the sudo of its connection
// for what is left for want of them.
type fileChange struct {
	c    *client
	root string
	g    *sudoGrant // nil without sudo
	// question says that the answer asks the person something, so that the same action goes on with another request.
	question bool
	// done is what can be taken back, and id its name.
	done *files.Change
	id   string
}

// changing runs fn for a request, from a goroutine of its own. If it asks for sudo, nothing happens unless that is open
// on this connection. The context fn gets ends with the connection and with sudo.
func (c *client) changing(at api.FilesAt, sudo bool, fn func(ctx context.Context, w *fileChange) (any, error)) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		root, err := c.fileRoot(at)
		if err != nil {
			return nil, err
		}
		return c.runChange(ctx, root, sudo, fn)
	})
}

func (c *client) runChange(ctx context.Context, root string, sudo bool, fn func(context.Context, *fileChange) (any, error)) (any, error) {
	w := &fileChange{c: c, root: root}
	defer func() {
		if w.id != "" { // an error came between
			w.undoable()
		}
	}()
	if !sudo {
		return fn(ctx, w)
	}
	var err error
	if w.g, err = c.askedSudo(); err != nil {
		return nil, err
	}
	defer func() {
		if w.question {
			c.returnSudo(w.g)
		} else {
			c.releaseSudo(w.g)
		}
	}()
	ctx, stop := w.g.during(ctx)
	defer stop()
	out, err := fn(ctx, w)
	question, err := c.askShared(w.g, err)
	w.question = w.question || question
	return out, err
}

// askedSudo is holdSudo for a request that asks for it. It says first if there can be none.
func (c *client) askedSudo() (*sudoGrant, error) {
	if err := sudoMissing(); err != nil {
		return nil, err
	}
	return c.holdSudo()
}

// returnSudo is releaseSudo for a request whose answer is a question, since the action goes on.
func (c *client) returnSudo(g *sudoGrant) {
	c.sudo.mu.Lock()
	if c.sudo.spent[g] && c.sudo.grant == nil && c.sudo.attempt == nil && !g.expired(time.Now()) {
		delete(c.sudo.spent, g)
		c.sudo.grant = g
		c.sudo.mu.Unlock()
		g.work.Done()
		return
	}
	c.sudo.mu.Unlock()
	c.releaseSudo(g)
}

// during returns a context that ends with sudo, also if its time ran out while the machine slept.
func (g *sudoGrant) during(ctx context.Context) (context.Context, func()) {
	ctx, stop := context.WithCancel(ctx)
	unhook := context.AfterFunc(g.over, stop)
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-tick.C:
				if g.expired(now) {
					g.end()
				}
			}
		}
	}()
	return ctx, func() { unhook(); stop() }
}

// service is what g gives, nil without one.
func (g *sudoGrant) service() *files.Elevated {
	if g == nil {
		return nil
	}
	return g.files
}

// lacking reports whether err leaves an entry as it was for want of rights alone.
func lacking(err error) bool {
	for _, other := range []error{files.ErrNoTrash, files.ErrAside, files.ErrLeft} {
		if errors.Is(err, other) {
			return false
		}
	}
	return lacksRights(err)
}

// ended reports whether err is there because g has ended.
func (g *sudoGrant) ended(err error) bool {
	return g != nil && (errors.Is(err, files.ErrEnded) || g.over.Err() != nil && errors.Is(err, files.ErrUnfinished))
}

// left says why err has left an entry, given how it is without sudo, and whether the entry waits for that.
func (g *sudoGrant) left(err error, plain func(error) string) (reason string, noRights bool) {
	if g.ended(err) {
		return errSudoEnded.text, true
	}
	return plain(err), g == nil && lacking(err) && sudoMissing() == nil
}

// refused is the answer for an error that has kept everything as it was.
func (g *sudoGrant) refused(err error, plain func(error) error) error {
	switch {
	case errors.Is(err, errSudoClosed), errors.Is(err, errSudoUnavailable), errors.Is(err, files.ErrShared):
		return err
	case g.ended(err):
		return errSudoEnded
	case g == nil && lacking(err) && sudoMissing() == nil:
		return because{errNoRights, wireError(plain(err)).Message}
	}
	return plain(err)
}

// goesOn joins what an earlier request of the same action has done, which id names.
func (w *fileChange) goesOn(id string) {
	if id == "" {
		return
	}
	u, ok := w.c.undo.take(id)
	if ok && u.root != w.root {
		w.c.undo.keep(u)
	} else if ok {
		w.id, w.done = id, u.change
	}
}

func (w *fileChange) add(change *files.Change) { w.done = change.With(w.done) }

// undoable keeps what w has done and returns its name for files.undo, "" if there is nothing to take back.
func (w *fileChange) undoable() string {
	id := cmp.Or(w.id, rand.Text()) // never the name of another connection
	w.id = ""
	return w.c.keepUndo(id, w.root, w.done)
}

// folder runs fn with more rights. An error of it is not about one entry.
func (w *fileChange) folder(ctx context.Context, fn func(*files.ElevatedFolder) error) error {
	folder, err := w.g.files.Folder(ctx, w.root)
	if err != nil {
		return err
	}
	err = fn(folder)
	w.add(folder.Change())
	return err
}

// tree runs fn with the rights of the server.
func (w *fileChange) tree(fn func(*files.Tree) error) error {
	tree, err := files.Open(w.root)
	if err != nil {
		return err
	}
	defer func() { _ = tree.Close() }()
	err = fn(tree)
	w.add(tree.Change())
	return err
}

// one makes a change of one entry with own, or if that lacks the rights and sudo is there, with more on ways. Then own
// has to leave everything as it was.
func (w *fileChange) one(ctx context.Context, ways []files.Way, own func(*files.Tree) error, more func(*files.ElevatedFolder) error) error {
	err := w.tree(own)
	if w.g == nil || !lacking(err) {
		return err
	}
	if err := w.guard(ctx, ways...); err != nil {
		return err
	}
	return w.folder(ctx, more)
}

// each is one for several entries. more gets only those that own leaves for want of rights. An error means that nothing
// has begun. So the ways of all entries count before own, which may do a part of them.
func (w *fileChange) each(ctx context.Context, paths []string, ways []files.Way, own func(*files.Tree) ([]files.Outcome, error),
	more func(*files.ElevatedFolder, []string) ([]files.Outcome, error),
) (out []files.Outcome, err error) {
	if err := w.guard(ctx, ways...); err != nil {
		return nil, err
	}
	begun := w.tree(func(t *files.Tree) (err error) { out, err = own(t); return err })
	if begun != nil && (w.g == nil || !lacking(begun)) {
		return nil, begun
	}
	if begun != nil {
		out = make([]files.Outcome, len(paths))
	}
	var left []int
	var which []string
	for i, p := range paths {
		if begun != nil || lacking(out[i].Err) {
			left, which = append(left, i), append(which, p)
		}
	}
	if w.g == nil || len(left) == 0 {
		return out, nil
	}
	var again []files.Outcome
	err = w.folder(ctx, func(f *files.ElevatedFolder) (err error) { again, err = more(f, which); return err })
	if err != nil && begun != nil {
		return nil, err
	}
	for n, i := range left {
		if err != nil {
			out[i].Err = err
		} else {
			out[i] = again[n]
		}
	}
	return out, nil
}

// filesList lists a folder, with sudo only if the server may not.
func (c *client) filesList(p api.FilesList) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		root, err := c.fileRoot(p.FilesAt)
		if err != nil {
			return nil, err
		}
		var entries []files.Entry
		var more, archived bool
		tree, err := files.Open(root)
		if err == nil {
			entries, more, err = tree.List(p.Path)
			archived = tree.InArchive(p.Path, true)
			_ = tree.Close()
		}
		if p.Sudo && lacksRights(err) {
			return c.listWithSudo(ctx, root, p)
		}
		if p.Sudo {
			c.spendSudo()
		}
		if err != nil {
			return nil, (*sudoGrant)(nil).refused(err, fileError)
		}
		out := exchange.ListPart(root, entries, more, p)
		out.ReadOnly = archived
		return out, nil
	})
}

func (c *client) listWithSudo(ctx context.Context, root string, p api.FilesList) (any, error) {
	g, err := c.askedSudo()
	if err != nil {
		return nil, err
	}
	release := c.releaseSudo
	defer func() { release(g) }()
	folder, err := g.files.Folder(ctx, root)
	if err != nil {
		return nil, g.refused(err, fileError)
	}
	entries, more, err := folder.List(ctx, p.Path)
	if err != nil {
		return nil, g.refused(err, fileError)
	}
	out := exchange.ListPart(root, entries, more, p)
	if out.Sudo = true; out.Next > 0 {
		release = c.returnSudo // the next part is of the same action
	}
	return out, nil
}
