package transfer

import (
	"encoding/json"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// desk answers the requests of a Manager as the user interface does, each method with the next of its answers.
type desk struct {
	m       *Manager
	answers map[string][]any
	asked   []string
	last    api.FilesCopy
}

// serve goes on until the only job is over or asks something.
func (d *desk) serve() Job {
	for j := d.m.Jobs()[0]; ; j = d.m.Jobs()[0] {
		if j.State.Over() || j.State == Asking {
			return j
		}
		<-d.m.Wake()
		for _, r := range d.m.Requests() {
			d.asked = append(d.asked, r.Method)
			next := d.answers[r.Method][0]
			d.answers[r.Method] = d.answers[r.Method][1:]
			if p, ok := r.Params.(api.FilesCopy); ok {
				d.last = p
			}
			if e, bad := next.(*proto.Error); bad {
				r.Done(nil, e)
				continue
			}
			raw, _ := json.Marshal(next)
			r.Done(raw, nil)
		}
	}
}

// A machine may have forgotten the job that is tried again, as after a new connection. Then all of it begins anew.
func TestWithinBeginsAnewWhereTheJobIsForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := New()
		defer m.Close()
		d := &desk{m: m, answers: map[string][]any{
			api.MethodFilesCopy: {
				api.FilesCopying{Job: "1"},
				api.FilesCopying{Taken: []api.CopyTaken{{Name: "b", Kind: api.FileKindFile}}},
				api.FilesCopying{Job: "2"},
			},
			api.MethodFilesJobRead: {
				api.FileJob{TotalFiles: 2},
				api.FileJob{Done: true, LeftCount: 1, Left: []api.FileLeft{{Name: "a", Reason: "no permission"}}, Undo: "u",
					Entries: []api.EntryCopied{{Status: api.FileFailed}, {Status: api.FileCopied, Name: "b"}}},
				api.FileJob{Done: true, Entries: []api.EntryCopied{{Status: api.FileCopied, Name: "a"}, {Status: api.FileCopied, Name: "b"}}},
			},
			api.MethodFilesJobAgain: {&proto.Error{Code: api.CodeNotFound}},
		}}
		id := m.Start(Order{From: Place{Machine: "x", At: api.FilesAt{Root: "/r"}}, To: Place{Machine: "x", At: api.FilesAt{Root: "/r", Path: "to"}},
			Paths: []string{"a", "b"}, Work: WorkWithin})
		if j := d.serve(); j.State != Done || j.Trouble != 1 || j.Undo != "u" || !slices.Equal(j.Names, []string{"b"}) {
			t.Fatalf("%+v", j)
		}
		m.Retry(id)
		if j := d.serve(); j.State != Asking || len(j.Taken) != 1 {
			t.Fatalf("%+v", j)
		}
		m.Answer(id, Replace)
		if j := d.serve(); j.State != Done || j.Trouble != 0 || !j.Replaced || j.Undo != "" || !slices.Equal(j.Names, []string{"a", "b"}) {
			t.Fatalf("%+v", j)
		}
		if d.last.Taken != api.CopyReplace || !slices.Equal(d.last.Names, []string{"b"}) {
			t.Errorf("%+v", d.last)
		}
		want := []string{api.MethodFilesCopy, api.MethodFilesJobRead, api.MethodFilesJobRead, api.MethodFilesJobAgain,
			api.MethodFilesCopy, api.MethodFilesCopy, api.MethodFilesJobRead}
		if !slices.Equal(d.asked, want) {
			t.Errorf("%q", d.asked)
		}
	})
}
