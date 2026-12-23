package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/exteditor"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() { methods[api.MethodFilesEdit] = handle((*client).filesEdit) }

func (c *client) filesEdit(p api.FilesEdit) (any, error) {
	if c.s.fileEditor() != config.EditorExternal {
		return api.FileEditing{}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(context.Context) (any, error) {
		file, err := c.editedFile(p.FilesAt)
		if err != nil {
			return nil, err
		}
		command, reason := editorCommand(paneGetenv(c.s.opts.Version))
		if reason != "" {
			return api.FileEditing{External: true, Reason: reason}, nil
		}
		// The path is absolute, so no name can be read as an option, and no shell is involved.
		l := api.Launch{Command: append(command, file)}
		if dir := filepath.Dir(file); validDir(dir) {
			l.Dir = dir
		}
		res, err := c.create(launch{Launch: l}, p.Focus, c.besideSpace(p.Space))
		if err != nil {
			return nil, err
		}
		made := res.(api.Created)
		return api.FileEditing{External: true, Space: made.Space, Tab: made.Tab, Pane: made.Pane}, nil
	})
}

// editedFile is the absolute path of the file, with the links followed: an editor that renames over the name
// would replace a link.
func (c *client) editedFile(at api.FilesAt) (string, error) {
	tree, root, err := c.openFiles(at)
	if err != nil {
		return "", err
	}
	defer func() { _ = tree.Close() }()
	name, err := tree.File(at.Path)
	if err != nil {
		return "", fileError(err)
	}
	return filepath.Join(root, filepath.FromSlash(name)), nil
}

// besideSpace splits the focused pane of the space or group, else its first one.
func (c *client) besideSpace(space state.ID) func(*state.Session) (*state.Tab, state.ID, error) {
	focused := c.focused()
	return func(s *state.Session) (*state.Tab, state.ID, error) {
		sp, group, err := s.FindPlace(space)
		if err != nil {
			return nil, "", err
		}
		tabs := sp.Tabs
		if group != nil {
			tabs = slices.DeleteFunc(slices.Clone(tabs), func(t *state.Tab) bool { return t.Group != group.ID })
		}
		if len(tabs) == 0 {
			return nil, "", fmt.Errorf("%w: the group has no tab", state.ErrNotFound)
		}
		at := tabs[0].PaneIDs()[0]
		for _, t := range tabs {
			if slices.Contains(t.PaneIDs(), focused) {
				at = focused
			}
		}
		id, err := s.SplitPane(at, state.Right, 0)
		if err != nil {
			return nil, "", err
		}
		_, t, err := s.FindPane(id)
		return t, id, err
	}
}

// paneGetenv reads the environment that a program in a pane gets.
func paneGetenv(version string) func(string) string {
	env := pty.BuildEnv(os.Environ(), nil, version)
	return func(name string) string {
		for _, kv := range slices.Backward(env) {
			if k, v, ok := strings.Cut(kv, "="); ok && k == name {
				return v
			}
		}
		return ""
	}
}

// editorCommand is the editor of VISUAL, else of EDITOR, or the reason why there is none.
func editorCommand(getenv func(string) string) (command []string, reason string) {
	set := getenv("VISUAL")
	if strings.TrimSpace(set) == "" {
		set = getenv("EDITOR")
	}
	if strings.TrimSpace(set) == "" {
		return nil, "neither VISUAL nor EDITOR is set"
	}
	e, err := exteditor.Resolve("", getenv)
	if err != nil {
		return nil, truncate(err.Error(), maxErrorText)
	}
	// The kit puts options before the user's own that keep a copy free of backup and undo files. Here the
	// user edits the file itself, so only their own words stay.
	words := strings.FieldsFunc(set, func(r rune) bool { return r == ' ' })
	own := e.Args[len(e.Args)-len(words)+1:]
	return append([]string{e.Path}, own...), ""
}
