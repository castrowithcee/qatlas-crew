package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	draftFormat = 1
	// maxDrafts bounds the drafts of a session, each at most files.MaxRead of text.
	maxDrafts = 64
)

var draftMu sync.Mutex

// draft is what a draft file holds.
type draft struct {
	Path     string    `json:"path"` // absolute
	Text     string    `json:"text"`
	Revision string    `json:"revision"`
	Encoding string    `json:"encoding"`
	EOL      string    `json:"eol,omitempty"`
	Time     time.Time `json:"time"`
}

func init() {
	methods[api.MethodDraftWrite] = handle((*client).draftWrite)
	methods[api.MethodDraftRead] = handle((*client).draftRead)
	methods[api.MethodDraftDrop] = handle((*client).draftDrop)
}

func absolute(root, rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }

// draftFile is where the draft of the file rel below root lies. Without a state folder it is empty.
func (s *Server) draftFile(root, rel string) (file, abs string) {
	if s.opts.StateDir == "" {
		return "", ""
	}
	abs = absolute(root, rel)
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(s.opts.StateDir, "drafts", hex.EncodeToString(sum[:16])+".json"), abs
}

// dropDraft removes the draft of a file, but never one of a format this version does not know.
func (s *Server) dropDraft(root, rel string) error {
	file, _ := s.draftFile(root, rel)
	if file == "" {
		return nil
	}
	draftMu.Lock()
	defer draftMu.Unlock()
	var fe *store.FormatError
	if err := store.ReadState(file, draftFormat, &draft{}); errors.As(err, &fe) || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return os.Remove(file)
}

// draftLater runs fn for the file a request names, which need not exist any more.
func (c *client) draftLater(at api.FilesAt, fn func(root string) (any, error)) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(context.Context) (any, error) {
		if _, err := files.Check(at.Path); err != nil || at.Path == "" {
			return nil, invalid("%v", files.ErrOutside)
		}
		root, err := c.fileRoot(at)
		if err != nil {
			return nil, err
		}
		return fn(root)
	})
}

func (c *client) draftWrite(p api.DraftWrite) (any, error) {
	return c.draftLater(p.FilesAt, func(root string) (any, error) {
		if err := checkDraft(p); err != nil {
			return nil, err
		}
		if err := c.s.draftable(root, p.Path); err != nil {
			return nil, err
		}
		file, abs := c.s.draftFile(root, p.Path)
		if file == "" {
			return api.DraftStored{}, nil
		}
		draftMu.Lock()
		defer draftMu.Unlock()
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return nil, invalid("cannot keep the draft")
		}
		if _, err := os.Lstat(file); errors.Is(err, fs.ErrNotExist) {
			if kept, _ := filepath.Glob(filepath.Join(globEscape(filepath.Dir(file)), "*.json")); len(kept) >= maxDrafts {
				return nil, invalid("too many drafts, save or discard one first")
			}
		}
		d := draft{Path: abs, Text: p.Text, Revision: p.Revision, Encoding: p.Encoding, EOL: p.EOL, Time: time.Now()}
		if err := store.WriteState(file, draftFormat, d); err != nil {
			c.s.log.Warn("a draft could not be written", "err", cause(err))
			return nil, invalid("cannot keep the draft")
		}
		return api.DraftStored{Available: true}, nil
	})
}

// checkDraft bounds a draft so that reading it back fits a frame.
func checkDraft(p api.DraftWrite) error {
	if !utf8.ValidString(p.Text) || strings.ContainsRune(p.Text, 0) {
		return invalid("%v", files.ErrText)
	}
	wire, _ := json.Marshal(p.Text)
	if len(p.Text) > files.MaxRead || len(wire) > maxFilePart {
		return invalid("%v", files.ErrTooLarge)
	}
	if len(p.Revision) > maxName || len(p.Encoding) > maxName || len(p.EOL) > maxName {
		return invalid("%v", files.ErrText)
	}
	return nil
}

// globEscape keeps a folder name from being read as a pattern. Windows has no escape character.
func globEscape(dir string) string {
	if filepath.Separator == '\\' {
		return strings.NewReplacer("[", "[[]").Replace(dir)
	}
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "*", `\*`, "?", `\?`).Replace(dir)
}

func (c *client) draftRead(p api.FilesAt) (any, error) {
	return c.draftLater(p, func(root string) (any, error) {
		file, abs := c.s.draftFile(root, p.Path)
		if file == "" {
			return api.Draft{}, nil
		}
		draftMu.Lock()
		defer draftMu.Unlock()
		var d draft
		var fe *store.FormatError
		switch err := store.ReadState(file, draftFormat, &d); {
		case errors.Is(err, fs.ErrNotExist):
			return api.Draft{Available: true}, nil
		case errors.As(err, &fe):
			return nil, invalid("the draft is of an unknown format %d", fe.Got)
		case err != nil || d.Path != abs:
			return nil, invalid("cannot read the draft")
		}
		return api.Draft{
			Available: true, Found: true, Text: d.Text, Revision: d.Revision, Encoding: d.Encoding, EOL: d.EOL,
			Time: millis(d.Time),
		}, nil
	})
}

func (c *client) draftDrop(p api.FilesAt) (any, error) {
	return c.draftLater(p, func(root string) (any, error) {
		if err := c.s.dropDraft(root, p.Path); err != nil {
			return nil, invalid("cannot remove the draft")
		}
		return api.DraftStored{Available: c.s.opts.StateDir != ""}, nil
	})
}
