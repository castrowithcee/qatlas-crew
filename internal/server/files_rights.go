package server

import (
	"errors"
	"io/fs"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

// errOnlySudo refuses a draft, which would put the text where the user of the server can read it.
var errOnlySudo = invalid("only sudo can read the file, no draft of it is kept")

// lacksRights reports whether the user of the server may not do it, but root might.
func lacksRights(err error) bool {
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, files.ErrDenied) || errors.Is(err, files.ErrRights)
}

// onFile runs own on the file of a request. Only if the rights of the server are not enough and the request asks for
// it, more runs with the sudo of this connection instead.
func (c *client) onFile(root string, sudo bool, own func(*files.Tree) error, more func(*files.Elevated) error) (elevated bool, err error) {
	if sudo {
		defer func() {
			if !isQuestion(err) { // else the action goes on
				c.spendSudo()
			}
		}()
	}
	tree, err := files.Open(root)
	if err == nil {
		err = own(tree)
		_ = tree.Close()
	}
	if !sudo || !lacksRights(err) {
		return false, err
	}
	if err := sudoMissing(); err != nil {
		return false, err
	}
	return true, c.withSudo(more)
}

// fileFailed is the answer for an error of onFile, given how it is without a way to more rights.
func fileFailed(err error, elevated bool, plain func(error) error) error {
	if errors.Is(err, errSudoClosed) || errors.Is(err, errSudoUnavailable) || isQuestion(err) {
		return err
	}
	if answer := plain(err); elevated || !lacksRights(err) || sudoMissing() != nil {
		return answer
	}
	return because{errNoRights, "your rights are not enough for this file"}
}

func (c *client) filesRead(p api.FilesRead) (any, error) {
	return c.atRoot(p.FilesAt, func(root string) (any, error) {
		var f files.Content
		var archived bool
		elevated, err := c.onFile(root, p.Sudo,
			func(t *files.Tree) (err error) {
				archived = t.InArchive(p.Path, false)
				f, err = t.Read(p.Path)
				return err
			},
			func(e *files.Elevated) (err error) { f, err = e.Read(root, p.Path); return err })
		if err != nil {
			return nil, fileFailed(err, elevated, fileError)
		}
		c.s.noteSudo(root, p.Path, elevated)
		if f.Revision == p.Revision {
			return api.FileContent{Root: root, Revision: f.Revision, Unchanged: true, Sudo: elevated, ReadOnly: archived}, nil
		}
		return api.FileContent{
			Root: root, Revision: f.Revision, Status: string(f.Status), Text: f.Text, Encoding: f.Encoding, EOL: f.EOL,
			Size: f.Size, Modified: millis(f.Modified), Sudo: elevated, Owner: f.Owner, ReadOnly: archived,
		}, nil
	})
}

func (c *client) filesWrite(p api.FilesWrite) (any, error) {
	return c.atRoot(p.FilesAt, func(root string) (any, error) {
		if err := files.Writable(root, nil, p.Path); err != nil {
			return nil, err
		}
		edit := files.Edit{Text: p.Text, Encoding: p.Encoding, EOL: p.EOL, Revision: p.Revision}
		return c.saveFile(root, p.Path, p.Sudo,
			func(t *files.Tree) (files.Saved, error) { return t.Save(p.Path, edit) },
			func(e *files.Elevated) (files.Saved, error) { return e.Save(root, p.Path, edit) })
	})
}

// saveFile saves a text with own, or as onFile does with more, and then drops its draft.
func (c *client) saveFile(root, rel string, sudo bool, own func(*files.Tree) (files.Saved, error),
	more func(*files.Elevated) (files.Saved, error),
) (out api.FileWritten, err error) {
	var saved files.Saved
	elevated, err := c.onFile(root, sudo,
		func(t *files.Tree) (err error) { saved, err = own(t); return err },
		func(e *files.Elevated) (err error) { saved, err = more(e); return err })
	if err != nil {
		return out, fileFailed(err, elevated, changeFailed)
	}
	out = api.FileWritten{Root: root, Status: api.FileSaved, Revision: saved.Revision}
	if saved.Changed {
		out.Status = api.FileChanged
	} else if err := c.s.dropDraft(root, rel); err != nil {
		c.s.log.Warn("a draft could not be removed", "err", cause(err))
	}
	return out, nil
}

// noteSudo remembers which files only sudo could read last, also when they are gone.
func (s *Server) noteSudo(root, rel string, elevated bool) {
	abs := absolute(root, rel)
	if elevated {
		s.onlySudo.Store(abs, true)
	} else {
		s.onlySudo.Delete(abs)
	}
}

// draftable refuses to keep a text that only sudo can read.
func (s *Server) draftable(root, rel string) error {
	if err := files.Writable(root, nil, rel); err != nil {
		return err
	}
	if _, secret := s.onlySudo.Load(absolute(root, rel)); secret {
		return errOnlySudo
	}
	tree, err := files.Open(root)
	if err == nil {
		err = tree.Readable(rel)
		_ = tree.Close()
	}
	if errors.Is(err, fs.ErrPermission) {
		return errOnlySudo
	}
	return nil
}
