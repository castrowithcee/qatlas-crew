package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// maxSharedListed bounds how many folders a question names, well below proto.MaxFrame.
	maxSharedListed = 100
	// maxSharedAsked bounds the questions of a sudo that wait for an answer.
	maxSharedAsked = 100
)

func init() { methods[api.MethodSudoConfirm] = handle((*client).sudoConfirm) }

// sharedQuestion refuses an action with sudo until the person has confirmed the folders where others may write.
type sharedQuestion struct {
	id      string
	folders []files.Shared
}

func (q *sharedQuestion) Error() string {
	first := q.folders[0]
	text := fmt.Sprintf("others may write in %q", first.Dir)
	if more := len(q.folders) - 1; more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return text + " (" + sharedReason(first) + "). This needs your confirmation, which a client that is too old cannot ask for: update it"
}

func sharedReason(s files.Shared) string {
	switch s.Why {
	case files.SharedOwner:
		return "it belongs to " + s.Who
	case files.SharedEveryone:
		return "everyone may write there"
	case files.SharedGroup:
		return "the group " + s.Who + " may write there"
	case files.SharedEntry:
		return "others may write there, and the entry belongs to " + s.Who
	}
	return "who may write there is not known"
}

func (q *sharedQuestion) wire() *proto.Error {
	data := api.SudoShared{Question: q.id, Total: len(q.folders)}
	for _, f := range q.folders[:min(len(q.folders), maxSharedListed)] {
		data.Folders = append(data.Folders, api.SharedFolder{Path: strings.ToValidUTF8(f.Dir, "\uFFFD"), Reason: f.Why, Name: f.Who})
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return &proto.Error{Code: api.CodeInternal}
	}
	return &proto.Error{Code: api.CodeSudoShared, Message: truncate(q.Error(), maxErrorText), Data: raw}
}

func isQuestion(err error) bool {
	var q *sharedQuestion
	return errors.As(err, &q)
}

// askShared turns the refusal err of an action with g into a question to the person. Then the action goes on with
// another request, so that g goes back to the connection. Any other err stays as it is.
func (c *client) askShared(g *sudoGrant, err error) (question bool, out error) {
	var shared *files.SharedError
	if g == nil || !errors.As(err, &shared) {
		return false, err
	}
	q := &sharedQuestion{id: rand.Text(), folders: shared.Folders}
	c.sudo.mu.Lock()
	defer c.sudo.mu.Unlock()
	if g.asked == nil || len(g.asked) >= maxSharedAsked {
		g.asked = map[string][]files.Shared{}
	}
	g.asked[q.id] = q.folders
	return true, q
}

// sudoConfirm takes the answer to a sharedQuestion. It holds for its folders and for the sudo that asked, which only
// this connection has.
func (c *client) sudoConfirm(p api.SudoConfirm) (any, error) {
	c.sudo.mu.Lock()
	defer c.sudo.mu.Unlock()
	g := c.sudo.grant
	if g == nil || g.expired(time.Now()) {
		return nil, errSudoClosed
	}
	folders, ok := g.asked[p.Question]
	if !ok {
		return nil, fmt.Errorf("%w: sudo does not ask this", state.ErrNotFound)
	}
	delete(g.asked, p.Question)
	dirs := make([]string, len(folders))
	for i, f := range folders {
		dirs[i] = f.Dir
	}
	g.files.Confirm(dirs)
	return nil, nil
}

// guard refuses a request with sudo whose ways lead through folders where others may write, as files.Elevated.Guard.
func (w *fileChange) guard(ctx context.Context, ways ...files.Way) error {
	if w.g == nil {
		return nil
	}
	return w.g.files.Guard(ctx, ways...)
}

// holdFor is holdSudo for a change on ways that goes on after the request.
func (c *client) holdFor(ctx context.Context, ways []files.Way) (*sudoGrant, error) {
	g, err := c.holdSudo()
	if err != nil {
		return nil, err
	}
	if err = g.files.Guard(ctx, ways...); err == nil {
		return g, nil
	}
	question, err := c.askShared(g, g.refused(err, fileError))
	if question {
		c.returnSudo(g)
	} else {
		c.releaseSudo(g)
	}
	return nil, err
}

// entries are the ways to paths below root. The change itself refuses one that leads out of it.
func entries(root string, deep bool, paths ...string) (out []files.Way) {
	for _, p := range paths {
		if _, err := files.Check(p); err == nil {
			out = append(out, files.Way{Path: path.Join(root, p), Deep: deep})
		}
	}
	return out
}
