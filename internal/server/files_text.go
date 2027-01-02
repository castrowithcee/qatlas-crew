package server

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

func init() {
	methods[api.MethodTextOpen] = handle((*client).textOpen)
	methods[api.MethodTextRead] = handle((*client).textRead)
	methods[api.MethodTextSave] = handle((*client).textSave)
	methods[api.MethodTextWrite] = handle((*client).textWrite)
	methods[api.MethodTextCommit] = handle((*client).textCommit)
	methods[api.MethodTextClose] = handle((*client).textClose)
}

// textLater runs fn from a goroutine of its own: no part of a text holds up a key press.
func (c *client) textLater(fn func() (any, error)) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(context.Context) (any, error) { return fn() })
}

func (c *client) textOpen(p api.FilesTextOpen) (any, error) {
	return c.atRoot(p.FilesAt, func(root string) (any, error) {
		if err := errors.Join(checkFirst(p.First), c.texts.room()); err != nil {
			return nil, err
		}
		ends := c.texts.ended()
		f, same, elevated, archived, err := c.readText(root, p)
		if errors.Is(err, files.ErrChanged) {
			return api.FileTextOpened{FileContent: api.FileContent{Root: root}, Changed: true}, nil
		}
		if err != nil {
			return nil, fileFailed(err, elevated, fileError)
		}
		c.s.noteSudo(root, p.Path, elevated)
		if same || f.Revision == p.Revision {
			return api.FileTextOpened{Stamp: largeStamp(f, p.Stamp), FileContent: api.FileContent{
				Root: root, Revision: p.Revision, Unchanged: true, Sudo: elevated, ReadOnly: archived}}, nil
		}
		out := api.FileTextOpened{Stamp: largeStamp(f, ""), FileContent: api.FileContent{
			Root: root, Revision: f.Revision, Status: string(f.Status), Encoding: f.Encoding, EOL: f.EOL,
			Size: f.Size, Modified: millis(f.Modified), Sudo: elevated, Owner: f.Owner, ReadOnly: archived,
		}}
		one := &openText{root: root, path: p.Path, text: f.Text, elevated: elevated}
		if !elevated && !archived {
			one.stamp = f.Stamp()
		}
		out.TextParts, err = c.firstPart(one, p.First, ends)
		return out, err
	})
}

func checkFirst(size int) error {
	if size < 0 || size > api.MaxTextPart {
		return invalid("a part has at most %d bytes", api.MaxTextPart)
	}
	return nil
}

// largeStamp is the stamp of a file whose reading is worth to be spared, known if it was not read.
func largeStamp(f files.Content, known string) string {
	if f.Size > files.MaxRead {
		return f.Stamp()
	}
	return known
}

// readText reads a file for textOpen. same says that it was not read, as it has the stamp of the request.
func (c *client) readText(root string, p api.FilesTextOpen) (f files.Content, same, elevated, archived bool, err error) {
	known := func(now string, err error) bool {
		same = err == nil && p.Revision != "" && now == p.Stamp
		return same
	}
	elevated, err = c.onFile(root, p.Sudo,
		func(t *files.Tree) (err error) {
			if archived = t.InArchive(p.Path, false); !archived && p.Stamp != "" && known(t.Stamp(p.Path)) {
				return t.Readable(p.Path)
			}
			f, err = t.ReadText(p.Path)
			return err
		},
		func(e *files.Elevated) (err error) {
			if same = false; p.Stamp != "" && known(e.Stamp(root, p.Path)) {
				return nil
			}
			f, err = e.ReadText(root, p.Path)
			return err
		})
	return f, same, elevated, archived, err
}

// firstPart gives the first bytes of a text, and keeps it if there are more.
func (c *client) firstPart(one *openText, first, ends int) (out api.TextParts, err error) {
	out = api.TextParts{Bytes: len(one.text), Data: []byte(one.text[:min(first, len(one.text))])}
	if len(out.Data) < len(one.text) {
		out.Transfer, err = c.texts.add(one, ends)
	}
	return out, err
}

func (c *client) textRead(p api.FilesTextRead) (any, error) {
	return c.textLater(func() (any, error) {
		one, err := c.texts.find(p.Transfer, false)
		if err != nil {
			return nil, err
		}
		if p.Size < 1 || p.Size > api.MaxTextPart || p.Offset < 0 || p.Offset > len(one.text) {
			return nil, invalid("a part has between 1 and %d bytes of the text", api.MaxTextPart)
		}
		rest := one.text[p.Offset:]
		out := api.FileTextPart{Data: []byte(rest[:min(p.Size, len(rest))]), Changed: one.changed()}
		if len(out.Data) == len(rest) {
			c.texts.drop(p.Transfer)
		}
		return out, nil
	})
}

// changed reports whether the file is no longer the one that was opened.
func (one *openText) changed() bool {
	if one.stamp == "" {
		return false
	}
	tree, err := files.Open(one.root)
	if err != nil {
		return true
	}
	defer func() { _ = tree.Close() }()
	now, err := tree.Stamp(one.path)
	return err != nil || now != one.stamp
}

func (c *client) textSave(p api.FilesTextSave) (any, error) {
	return c.atRoot(p.FilesAt, func(root string) (any, error) {
		one := &openText{root: root, path: p.Path, data: p.Data,
			save: &saving{size: p.Size, revision: p.Revision, encoding: p.Encoding, eol: p.EOL, sudo: p.Sudo, draft: p.Draft}}
		switch {
		case p.Size > files.MaxTextUTF8:
			return nil, invalid("%v", files.ErrTooLarge)
		case p.Size < 0 || len(p.Data) > api.MaxTextPart || len(p.Data) > 0 && len(p.Data) != p.Size:
			return nil, invalid("the text is not as long as its size")
		}
		if err := files.Writable(root, nil, p.Path); err != nil {
			return nil, err
		}
		if len(p.Data) == p.Size && !p.Draft {
			return c.saveText(one)
		}
		if err := c.texts.room(); err != nil {
			return nil, err
		}
		if !p.Draft {
			if out, err := c.foresee(one); err != nil || out.Status != "" {
				return out, err
			}
		}
		one.data = append(make([]byte, 0, p.Size), p.Data...)
		id, err := c.texts.add(one, 0)
		if err != nil {
			return nil, err
		}
		return api.FileTextSaved{Root: root, Status: api.FileOpen, Transfer: id}, nil
	})
}

// foresee spares a client to send a text that cannot be saved. saveText looks at everything again.
func (c *client) foresee(one *openText) (out api.FileTextSaved, err error) {
	tree, err := files.Open(one.root)
	var now files.Saved
	if err == nil {
		now, err = tree.Savable(one.path, one.save.revision)
		_ = tree.Close()
	}
	switch {
	case one.save.sudo && lacksRights(err):
		return out, c.sudoReady()
	case err != nil:
		return out, fileFailed(err, false, changeFailed)
	case now.Changed:
		out = api.FileTextSaved{Root: one.root, Status: api.FileChanged, Revision: now.Revision}
	}
	return out, nil
}

// sudoReady says why no request can use the sudo of the connection.
func (c *client) sudoReady() error {
	if err := sudoMissing(); err != nil {
		return err
	}
	c.sudo.mu.Lock()
	defer c.sudo.mu.Unlock()
	if c.sudo.grant == nil {
		return errSudoClosed
	}
	return nil
}

func (c *client) saveText(one *openText) (any, error) {
	edit := files.Edit{Text: string(one.data), Encoding: one.save.encoding, EOL: one.save.eol, Revision: one.save.revision}
	out, err := c.saveFile(one.root, one.path, one.save.sudo,
		func(t *files.Tree) (files.Saved, error) { return t.SaveText(one.path, edit) },
		func(e *files.Elevated) (files.Saved, error) { return e.SaveText(one.root, one.path, edit) })
	if err != nil {
		return nil, err
	}
	return api.FileTextSaved{Root: out.Root, Status: out.Status, Revision: out.Revision}, nil
}

func (c *client) textWrite(p api.FilesTextWrite) (any, error) {
	return c.textLater(func() (any, error) {
		one, err := c.texts.find(p.Transfer, true)
		if err != nil {
			return nil, err
		}
		one.busy.Lock()
		defer one.busy.Unlock()
		if len(p.Data) > api.MaxTextPart || p.Offset != len(one.data) || len(p.Data) > one.save.size-len(one.data) {
			c.texts.drop(p.Transfer)
			return nil, invalid("the part does not follow the one before")
		}
		one.data = append(one.data, p.Data...)
		return nil, nil
	})
}

// arrived takes a text that is there as a whole.
func (c *client) arrived(id uint64, draft bool) (*openText, error) {
	one, err := c.texts.take(id)
	if err != nil {
		return nil, err
	}
	one.busy.Lock()
	defer one.busy.Unlock()
	if len(one.data) != one.save.size || one.save.draft != draft {
		return nil, invalid("the text has not arrived as a whole")
	}
	return one, nil
}

func (c *client) textCommit(p api.FilesText) (any, error) {
	return c.textLater(func() (any, error) {
		one, err := c.arrived(p.Transfer, false)
		if err != nil {
			return nil, err
		}
		out, err := c.saveText(one)
		if isQuestion(err) { // the same request comes again once the person has confirmed
			c.texts.back(p.Transfer, one)
		}
		return out, err
	})
}

func (c *client) textClose(p api.FilesText) (any, error) {
	c.texts.drop(p.Transfer)
	return nil, nil
}
