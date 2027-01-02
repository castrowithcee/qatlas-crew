package server

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/textpatch"
)

func init() {
	methods[api.MethodDraftPatch] = handle((*client).draftPatch)
	methods[api.MethodDraftOpen] = handle((*client).draftOpen)
}

func (c *client) draftPatch(p api.DraftPatch) (any, error) {
	return c.draftLater(p.FilesAt, func(root string) (any, error) {
		added := string(p.Data)
		if p.Transfer != 0 {
			one, err := c.arrived(p.Transfer, true)
			if err != nil || one.root != root || one.path != p.Path || len(p.Data) > 0 {
				return nil, invalid("the text of the draft has not arrived")
			}
			added = string(one.data)
		}
		switch {
		case len(p.Edits) > api.MaxTextEdits || len(p.Data) > api.MaxTextPart:
			return nil, invalid("at most %d edits with %d bytes", api.MaxTextEdits, api.MaxTextPart)
		case len(p.Revision) > maxName || len(p.Encoding) > maxName:
			return nil, invalid("%v", files.ErrText)
		}
		if err := c.s.draftable(root, p.Path); err != nil {
			return nil, err
		}
		return c.s.patchDraft(root, p, added)
	})
}

func (s *Server) patchDraft(root string, p api.DraftPatch, added string) (any, error) {
	file, abs := s.draftFile(root, p.Path)
	if file == "" {
		return api.DraftPatched{}, nil
	}
	draftMu.Lock()
	defer draftMu.Unlock()
	base, known, err := draftBase(file, abs, root, p)
	if err != nil || !known {
		return api.DraftPatched{DraftStored: api.DraftStored{Available: true}, Unknown: true}, err
	}
	text, err := textpatch.Apply(base, p.Edits, added, files.MaxTextUTF8)
	if err != nil {
		return nil, invalid("%v", err)
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return nil, invalid("%v", files.ErrText)
	}
	if textpatch.Sum(text) != p.Sum {
		return nil, invalid("the draft is not the text that was meant")
	}
	d := draft{Path: abs, Text: text, Revision: p.Revision, Encoding: p.Encoding, EOL: p.EOL, Time: time.Now()}
	if err := s.keepDraft(file, d); err != nil {
		return nil, err
	}
	return api.DraftPatched{DraftStored: api.DraftStored{Available: true}}, nil
}

// draftBase is the text that the edits are for, if the server has it: nothing, that of the last draft or of the file.
func draftBase(file, abs, root string, p api.DraftPatch) (text string, known bool, err error) {
	if p.Base == "" {
		return "", true, nil
	}
	d, found, err := readDraft(file, abs)
	if found && textpatch.Sum(d.Text) == p.Base {
		return d.Text, true, nil
	}
	tree, err := files.Open(root)
	if err != nil {
		return "", false, nil
	}
	defer func() { _ = tree.Close() }()
	f, err := tree.ReadText(p.Path)
	return f.Text, err == nil && f.Status == files.StatusText && textpatch.Sum(f.Text) == p.Base, nil
}

func (c *client) draftOpen(p api.DraftOpen) (any, error) {
	return c.draftLater(p.FilesAt, func(root string) (any, error) {
		if err := checkFirst(p.First); err != nil {
			return nil, err
		}
		file, abs := c.s.draftFile(root, p.Path)
		if file == "" {
			return api.DraftOpened{}, nil
		}
		read := readDraft
		if p.Look {
			read = draftInfo
		}
		draftMu.Lock()
		d, found, err := read(file, abs)
		draftMu.Unlock()
		if err != nil || !found {
			return api.DraftOpened{Draft: api.Draft{Available: true}}, err
		}
		out := api.DraftOpened{Draft: d.wire()}
		out.Text = ""
		if p.Look {
			return out, nil
		}
		out.TextParts, err = c.firstPart(&openText{root: root, path: p.Path, text: d.Text}, p.First, 0)
		return out, err
	})
}
