package transfer

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Request is one of a WorkWithin. It has to go over the connection of the user interface to the machine, as only the
// connection that copies can take the copies back.
type Request struct {
	Job     int
	Machine string
	Method  string
	Params  any
	// Done takes the answer. The error is ErrLost if there is no connection, or no longer the one of the last request
	// that began a try: MethodFilesCopy or MethodFilesJobAgain.
	Done func(json.RawMessage, error)
}

// Requests returns those that came since the last call. Wake gets a value for a new one.
func (m *Manager) Requests() []Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.requests
	m.requests = nil
	return out
}

// send hands a request to the user interface. The caller holds mu.
func (m *Manager) send(j *job, method string, params any, done func(json.RawMessage, error)) {
	m.requests = append(m.requests, Request{Job: j.ID, Machine: j.Order.From.Machine, Method: method, Params: params, Done: done})
	m.poke()
}

// asker makes the requests of a job that its machine does by itself.
type asker struct{ j *job }

func (w asker) ask(ctx context.Context, method string, params, out any) error {
	type answer struct {
		raw json.RawMessage
		err error
	}
	answered := make(chan answer, 1)
	w.j.m.mu.Lock()
	w.j.m.send(w.j, method, params, func(raw json.RawMessage, err error) { answered <- answer{raw, err} })
	w.j.m.mu.Unlock()
	select {
	case a := <-answered:
		if a.err == nil && out != nil && json.Unmarshal(a.raw, out) != nil {
			return errAnswer
		}
		return a.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ReadJob implements follower.
func (w asker) ReadJob(ctx context.Context, p api.FileJobRef) (out api.FileJob, err error) {
	return out, w.ask(ctx, api.MethodFilesJobRead, p, &out)
}

// EndJob implements follower.
func (w asker) EndJob(ctx context.Context, p api.FileJobRef) error {
	return w.ask(ctx, api.MethodFilesJobEnd, p, nil)
}

// alone copies or moves within a machine, which does it by itself.
func (j *job) alone(ctx context.Context) error {
	w := asker{j}
	paths := slices.Concat(j.Order.Paths, j.below)
	ref, err := j.startWithin(ctx, w, paths)
	if err != nil {
		if code(err) == api.CodeNoRights {
			j.change(func() { j.NoRights = true })
		}
		return blame(j.Order.From, err)
	}
	j.change(func() { j.State = Copying })
	got, err := j.follow(ctx, w, ref)
	if ctx.Err() != nil && j.m.ctx.Err() == nil {
		j.end(w, ref)
		got, _ = j.follow(j.m.ctx, w, ref) // what is there by now can be taken back
	}
	if !got.Done {
		return err
	}
	if why := j.placed(got, ref, paths); err == nil {
		err = why
	}
	return err
}

// startWithin does not end with a Stop, as startRemote.
func (j *job) startWithin(ctx context.Context, w asker, paths []string) (api.FileJobRef, error) {
	if ref := (api.FileJobRef{Job: j.rest}); j.rest != "" {
		err := w.ask(j.m.ctx, api.MethodFilesJobAgain, api.FileJobAgain{Job: j.rest, Sudo: j.Sudo}, nil)
		if _, forgotten := refused(err); !forgotten || j.Sudo && code(err) != api.CodeNotFound {
			return ref, err
		}
		j.rest = ""
		j.change(func() { j.Undo, j.Names = "", nil })
	}
	o := j.Order
	p := api.FilesCopy{FilesAt: o.To.At, From: api.FilesAt{Space: o.From.At.Space, Root: o.From.At.Root}, Paths: paths,
		Move: o.Move, Sudo: j.Sudo}
	var got api.FilesCopying
	if err := w.ask(j.m.ctx, api.MethodFilesCopy, p, &got); err != nil {
		return api.FileJobRef{}, err
	}
	if len(got.Taken) > 0 {
		var taken []Taken
		for _, t := range got.Taken {
			taken, p.Names = append(taken, Taken(t)), append(p.Names, t.Name)
		}
		choice, err := j.ask(ctx, taken)
		if err != nil {
			return api.FileJobRef{}, err
		}
		j.change(func() { j.Replaced = choice == Replace })
		p.Taken = map[Choice]string{KeepBoth: api.CopyKeepBoth, Replace: api.CopyReplace, Skip: api.CopySkip}[choice]
		got = api.FilesCopying{}
		if err := w.ask(j.m.ctx, api.MethodFilesCopy, p, &got); err != nil {
			return api.FileJobRef{}, err
		}
	}
	if got.Job == "" {
		return api.FileJobRef{}, errAnswer
	}
	return api.FileJobRef{Job: got.Job}, nil
}

// placed takes in what became of each path, and says why the job failed.
func (j *job) placed(got api.FileJob, ref api.FileJobRef, paths []string) error {
	if len(got.Entries) != len(paths) && !got.Failed {
		return blame(j.Order.From, errAnswer)
	}
	j.change(func() {
		j.Names, j.NoRights = nil, got.NoRights
		if j.rest = ""; got.Failed || got.LeftCount > 0 {
			j.rest = ref.Job
		}
		for _, l := range got.Left {
			j.Problems = append(j.Problems, Problem{Path: l.Name, Reason: l.Reason})
		}
		j.Trouble, j.Undo = max(got.LeftCount, len(got.Left)), got.Undo
		for i, e := range got.Entries[:min(len(got.Entries), len(paths))] {
			if e.Name == "" || e.Status != api.FileCopied && e.Status != api.FileMoved {
				continue
			}
			j.Names = append(j.Names, e.Name)
			if e.Status == api.FileMoved {
				j.Moved = append(j.Moved, Moved{paths[i], path.Join(j.Order.To.At.Path, e.Name)})
			}
		}
	})
	if got.Failed {
		return blame(j.Order.From, errors.New(got.Reason))
	}
	return nil
}

// forget has the machine forget what a job has left. The caller holds mu.
func (m *Manager) forget(j *job) {
	if j.rest != "" {
		m.send(j, api.MethodFilesJobEnd, api.FileJobRef{Job: j.rest}, func(json.RawMessage, error) {})
	}
}
