package transfer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Work is what a job does.
type Work int

const (
	// WorkCopy copies from one place to another.
	WorkCopy Work = iota
	// WorkPack makes an archive of Paths, which share a folder, in that folder.
	WorkPack
	// WorkUnpack unpacks the archive of the only path beside itself.
	WorkUnpack
	// WorkZip packs Paths into a temporary zip file of their machine, copies that and removes it.
	WorkZip
	// WorkWithin copies or moves entries within one machine, which needs proto.CapFilesCopy and does it by itself. Its
	// requests come from Manager.Requests, and the ways to the two places are not used.
	WorkWithin
)

// stays reports that a job goes on at its machine when this client is gone.
func (w Work) stays() bool { return w == WorkPack || w == WorkUnpack }

// ErrPackOutdated means that the server of a machine cannot pack and unpack yet.
var ErrPackOutdated = fmt.Errorf("%w to pack and unpack files", ErrOutdated)

// Packer is a Side that packs and unpacks on its machine.
type Packer interface {
	StartPack(context.Context, api.FilesPack) (api.FileJobStarted, error)
	StartUnpack(context.Context, api.FilesAt) (api.FileJobStarted, error)
	StartDownload(context.Context, api.FilesPack) (api.FileJobStarted, error)
	follower
}

// follower reads and stops the jobs of a machine.
type follower interface {
	ReadJob(context.Context, api.FileJobRef) (api.FileJob, error)
	EndJob(context.Context, api.FileJobRef) error
}

func (s *server) StartPack(ctx context.Context, p api.FilesPack) (api.FileJobStarted, error) {
	return request[api.FileJobStarted](ctx, s, api.MethodFilesPack, p)
}

func (s *server) StartUnpack(ctx context.Context, p api.FilesAt) (api.FileJobStarted, error) {
	return request[api.FileJobStarted](ctx, s, api.MethodFilesUnpack, p)
}

func (s *server) StartDownload(ctx context.Context, p api.FilesPack) (api.FileJobStarted, error) {
	return request[api.FileJobStarted](ctx, s, api.MethodFilesPackDownload, p)
}

func (s *server) ReadJob(ctx context.Context, p api.FileJobRef) (api.FileJob, error) {
	return request[api.FileJob](ctx, s, api.MethodFilesJobRead, p)
}

func (s *server) EndJob(ctx context.Context, p api.FileJobRef) error {
	_, err := request[json.RawMessage](ctx, s, api.MethodFilesJobEnd, p)
	return err
}

const (
	// pollEvery keeps a server that answers at once from being asked without pause.
	pollEvery = 100 * time.Millisecond
	// endWait bounds how long a stopped job waits for the server to take note.
	endWait = 10 * time.Second
)

// Drop stops following a job. Unlike Stop, what packs or unpacks on the machine goes on.
func (m *Manager) Drop(id int) {
	m.with(id, func(j *job) {
		j.dropped = true
		j.stop()
	})
}

// folderNames splits the paths of a job into the folder they share and their names.
func folderNames(paths []string) (dir string, names []string) {
	for _, p := range paths {
		names = append(names, path.Base(p))
		if dir = path.Dir(p); dir == "." {
			dir = ""
		}
	}
	return dir, names
}

// packRequest is what files.pack and files.pack.download ask for.
func (j *job) packRequest() api.FilesPack {
	dir, names := folderNames(j.Order.Paths)
	at := j.Order.From.At
	at.Path = dir
	return api.FilesPack{FilesAt: at, Names: names, Name: j.Order.Name, Format: j.Order.Format}
}

// remote packs or unpacks on the machine.
func (j *job) remote(ctx context.Context) error {
	l, err := j.m.join(ctx, j.Order.From)
	if err != nil {
		return err
	}
	defer j.m.leave(j.Order.From, l)
	p, ok := l.Side.(Packer)
	if !ok {
		return blame(j.Order.From, ErrPackOutdated)
	}
	ref, err := j.startRemote(p)
	if err != nil {
		return blame(j.Order.From, err)
	}
	j.change(func() { j.State = Packing })
	made, err := j.follow(ctx, p, ref)
	if ctx.Err() != nil && !j.abandoned() {
		j.end(p, ref)
	}
	if err == nil {
		err = j.took(made)
	}
	if err != nil {
		return err
	}
	j.change(func() { j.MadeRoot, j.Made = made.Root, made.Path })
	return nil
}

// startRemote does not end with a Stop, as the id of a job that has begun would be lost.
func (j *job) startRemote(p Packer) (api.FileJobRef, error) {
	var started api.FileJobStarted
	var err error
	switch j.Order.Work {
	case WorkUnpack:
		at := j.Order.From.At
		at.Path = j.Order.Paths[0]
		started, err = p.StartUnpack(j.m.ctx, at)
	case WorkZip:
		started, err = p.StartDownload(j.m.ctx, j.packRequest())
	default:
		started, err = p.StartPack(j.m.ctx, j.packRequest())
	}
	if errors.Is(err, ErrOutdated) {
		err = ErrPackOutdated
	}
	return api.FileJobRef{Job: started.Job}, err
}

func (j *job) abandoned() bool {
	j.m.mu.Lock()
	defer j.m.mu.Unlock()
	return j.dropped || j.m.ctx.Err() != nil
}

func (j *job) end(p follower, ref api.FileJobRef) {
	ctx, cancel := context.WithTimeout(j.m.ctx, endWait)
	defer cancel()
	_ = p.EndJob(ctx, ref) // the job may be over and forgotten
}

// follow reads how a job of the server stands until it is over.
func (j *job) follow(ctx context.Context, p follower, ref api.FileJobRef) (api.FileJob, error) {
	for {
		got, err := p.ReadJob(ctx, ref)
		if ctx.Err() != nil {
			return got, ctx.Err()
		}
		if err != nil {
			return got, blame(j.Order.From, err)
		}
		j.progress(func() {
			j.Entries, j.EntriesDone = got.TotalFiles, got.Files
			j.Bytes, j.BytesDone = got.TotalBytes, got.Bytes
		})
		if got.Done {
			return got, nil
		}
		select {
		case <-time.After(pollEvery):
		case <-ctx.Done():
			return got, ctx.Err()
		}
	}
}

// took keeps what stayed out of an ended job, and says why it failed.
func (j *job) took(got api.FileJob) error {
	j.change(func() {
		for _, l := range slices.Concat(got.Unread, got.Left) {
			j.Problems = append(j.Problems, Problem{Path: l.Name, Reason: l.Reason, LeftOut: true})
		}
		j.Trouble = max(got.LeftCount+got.UnreadCount, len(j.Problems))
		j.Unread, j.Leftover = got.UnreadCount, got.Leftover
	})
	if got.Failed {
		return blame(j.Order.From, errors.New(got.Reason))
	}
	return nil
}

// zip packs on the machine, copies the archive over the same connection and has it removed.
func (j *job) zip(ctx context.Context) error {
	l, err := j.m.join(ctx, j.Order.From)
	if err != nil {
		return err
	}
	defer j.m.leave(j.Order.From, l) // the archive goes with the connection, so it is held until the end
	p, ok := l.Side.(Packer)
	if !ok {
		return blame(j.Order.From, ErrPackOutdated)
	}
	ref, err := j.startRemote(p)
	if err != nil {
		return blame(j.Order.From, err)
	}
	defer j.end(p, ref)
	j.change(func() { j.State = Packing })
	made, err := j.follow(ctx, p, ref)
	if err == nil {
		err = j.took(made)
	}
	if err != nil {
		return err
	}
	j.change(func() {
		j.State = Preparing
		j.Order.From.At, j.Order.Paths = api.FilesAt{Root: made.Root}, []string{made.Path}
		j.Entries, j.EntriesDone, j.Bytes, j.BytesDone = 0, 0, 0, 0
	})
	return j.copies(ctx)
}
