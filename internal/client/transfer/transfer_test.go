package transfer

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// fakeSide is a machine that answers as a test says, and otherwise takes everything.
type fakeSide struct {
	list func(api.TransferList) (api.TransferListed, error)
	read func(api.TransferRead) (api.TransferContents, error)
	put  func(api.TransferNew) api.TransferOutcome

	mu     sync.Mutex
	taken  map[string]string // name to kind
	news   []api.TransferNew
	ended  []api.TransferEnd
	gone   []api.TransferMoved
	keep   map[string]string // why an original stays
	stale  string            // an original that has changed
	broken error             // of Finish
	opened int
	closed int
}

func (f *fakeSide) open(context.Context) (Side, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened++
	return f, nil
}

func (f *fakeSide) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed++
	return nil
}

func (f *fakeSide) List(_ context.Context, p api.TransferList) (api.TransferListed, error) {
	if f.list != nil {
		return f.list(p)
	}
	out := api.TransferListed{Root: "/from"}
	for i := range p.Paths {
		out.Entries = append(out.Entries, api.TransferEntry{Index: i, Kind: api.FileKindFile, Size: 3, Revision: "r"})
	}
	return out, nil
}

func (f *fakeSide) Read(_ context.Context, p api.TransferRead) (out api.TransferContents, err error) {
	if f.read != nil {
		return f.read(p)
	}
	for _, w := range p.Parts {
		out.Parts = append(out.Parts, api.TransferData{Status: api.TransferDone, Data: make([]byte, w.Size)})
	}
	return out, nil
}

func (f *fakeSide) Check(_ context.Context, p api.TransferCheck) (api.TransferNames, error) {
	out := api.TransferNames{Root: "/to"}
	for _, n := range p.Names {
		out.Names = append(out.Names, api.TransferName{Kind: f.taken[n], Free: n + " 2"})
	}
	return out, nil
}

func (f *fakeSide) Put(_ context.Context, p api.TransferPut) (out api.TransferOutcomes, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, e := range p.Entries {
		o := api.TransferOutcome{Status: api.TransferDone}
		if f.put != nil {
			o = f.put(e)
		}
		f.news = append(f.news, e)
		out.Entries = append(out.Entries, o)
	}
	return out, nil
}

func (f *fakeSide) Part(context.Context, api.TransferPart) (api.TransferOutcome, error) {
	return api.TransferOutcome{Status: api.TransferFailed, Reason: "no room"}, nil
}

func (f *fakeSide) End(_ context.Context, p api.TransferEnd) (api.TransferOutcome, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ended = append(f.ended, p)
	return api.TransferOutcome{Status: api.TransferDone}, nil
}

func (f *fakeSide) Finish(_ context.Context, p api.TransferFinish) (out api.TransferOutcomes, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, e := range p.Entries {
		o := api.TransferOutcome{Status: api.TransferDone}
		if e.Path == f.stale {
			o = api.TransferOutcome{Status: api.TransferChanged, Reason: "it changed"}
		} else if why := f.keep[e.Path]; why != "" {
			o = api.TransferOutcome{Status: api.TransferFailed, Reason: why}
		} else {
			f.gone = append(f.gone, e)
		}
		out.Entries = append(out.Entries, o)
	}
	return out, f.broken
}

func order(from, to *fakeSide, paths ...string) Order {
	return Order{From: Place{Machine: "a", Name: "a", Open: from.open}, To: Place{Machine: "b", Name: "b", Open: to.open}, Paths: paths}
}

// only returns the one job, after everything that needs no time has happened.
func only(t *testing.T, m *Manager, want State) Job {
	t.Helper()
	synctest.Wait()
	j := m.Jobs()[0]
	if j.State != want {
		t.Fatalf("state %d, want %d: %+v", j.State, want, j)
	}
	return j
}

func TestNamesAndAnswers(t *testing.T) {
	for choice, want := range map[Choice][]string{
		KeepBoth: {"f 2", "F 2", "new"}, Replace: {"f!", "F 2", "new"}, Skip: {"F 2", "new"},
	} {
		synctest.Test(t, func(t *testing.T) {
			from, to := &fakeSide{}, &fakeSide{taken: map[string]string{"f": api.FileKindFile}}
			m := New()
			defer m.Close()
			id := m.Start(order(from, to, "x/f", "y/F", "new", "new"))
			if j := only(t, m, Asking); !slices.Equal(j.Taken, []Taken{{"f", api.FileKindFile}}) || to.closed != 1 {
				t.Errorf("%+v, closed %d", j.Taken, to.closed)
			}
			m.Answer(id, choice)
			only(t, m, Done)
			var got []string
			for _, n := range to.news {
				if n.Replace {
					n.Path += "!"
				}
				got = append(got, n.Path)
			}
			if !slices.Equal(got, want) {
				t.Errorf("choice %d: %v, want %v", choice, got, want)
			}
			if from.opened != 2 || from.closed != 2 || to.closed != 2 {
				t.Errorf("%d connections, %d and %d closed", from.opened, from.closed, to.closed)
			}
		})
	}
}

// A source can say what it likes: it neither gets a name replaced that differs only in case nor keeps the client busy
// or full for ever.
func TestSourceIsNotTrusted(t *testing.T) {
	entry := func(e api.TransferEntry) func(api.TransferList) (api.TransferListed, error) {
		return func(api.TransferList) (api.TransferListed, error) {
			return api.TransferListed{Root: "/", Entries: []api.TransferEntry{e}, Cursor: []byte("more")}, nil
		}
	}
	for name, list := range map[string]func(api.TransferList) (api.TransferListed, error){
		"index": entry(api.TransferEntry{Index: 1, Kind: api.FileKindFile}),
		"size":  entry(api.TransferEntry{Size: -1, Kind: api.FileKindFile}),
		"nothing": func(api.TransferList) (api.TransferListed, error) {
			return api.TransferListed{Cursor: []byte("x")}, nil
		},
		"endless": func(api.TransferList) (api.TransferListed, error) {
			return api.TransferListed{Root: "/", Entries: make([]api.TransferEntry, 50_000), Cursor: []byte("x")}, nil
		},
	} {
		synctest.Test(t, func(t *testing.T) {
			m := New()
			defer m.Close()
			m.Start(order(&fakeSide{list: list}, &fakeSide{}, "f"))
			if j := only(t, m, Failed); !errors.Is(j.Err, errAnswer) && !errors.Is(j.Err, ErrTooMuch) {
				t.Errorf("%s: %v", name, j.Err)
			}
		})
	}
	synctest.Test(t, func(t *testing.T) {
		m, to := New(), &fakeSide{taken: map[string]string{"d": api.FileKindDir}}
		defer m.Close()
		id := m.Start(order(&fakeSide{list: func(api.TransferList) (api.TransferListed, error) {
			return api.TransferListed{Root: "/", Entries: []api.TransferEntry{{Kind: api.FileKindDir},
				{Path: "a", Kind: api.FileKindFile}, {Path: "A", Kind: api.FileKindFile}}}, nil
		}}, to, "d"))
		only(t, m, Asking)
		m.Answer(id, Replace)
		only(t, m, Done)
		if len(to.news) != 3 || !to.news[1].Replace || to.news[2].Replace {
			t.Errorf("%+v", to.news)
		}
	})
}

// The target refuses a path that leads out of its item, so it has to see it as the source has named it.
func TestPathsOfASourceAreNotTidied(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, to := New(), &fakeSide{}
		defer m.Close()
		m.Start(order(&fakeSide{list: func(api.TransferList) (api.TransferListed, error) {
			return api.TransferListed{Root: "/", Entries: []api.TransferEntry{{Kind: api.FileKindDir}, {Path: "../x", Kind: api.FileKindFile}}}, nil
		}}, to, "d"))
		only(t, m, Done)
		if len(to.news) != 2 || to.news[1].Path != "d/../x" {
			t.Errorf("%+v", to.news)
		}
	})
}

// troubled is a folder of which a part fails at first.
func troubled() (from, to *fakeSide, mend func()) {
	full := true
	from = &fakeSide{list: func(api.TransferList) (api.TransferListed, error) {
		return api.TransferListed{Root: "/", Entries: []api.TransferEntry{
			{Kind: api.FileKindDir, Modified: 5}, {Path: ".bad", Kind: api.FileKindDir}, {Path: ".bad/f", Kind: api.FileKindFile},
			{Path: "large", Kind: api.FileKindFile, Size: 1 << 30}, {Path: "ok", Kind: api.FileKindFile, Size: 1},
			{Path: "pipe", Kind: api.FileKindOther, Reason: "special"},
		}}, nil
	}}
	to = &fakeSide{put: func(e api.TransferNew) api.TransferOutcome {
		switch {
		case full && e.Path == "d/.bad":
			return api.TransferOutcome{Status: api.TransferFailed, Reason: "name"}
		case full && e.Path == "d/large":
			return api.TransferOutcome{Status: api.TransferOpen, Upload: 7}
		}
		return api.TransferOutcome{Status: api.TransferDone, Made: e.Kind == api.FileKindDir && !e.Stamp}
	}}
	return from, to, func() { full, to.news = false, nil }
}

// said describes problems and new entries, in the order of their paths.
func said(problems []Problem, news []api.TransferNew) (out []string) {
	for _, p := range problems {
		out = append(out, fmt.Sprintf("%s: %s, left out %v", p.Path, p.Reason, p.LeftOut))
	}
	for _, n := range news {
		out = append(out, fmt.Sprintf("%s: again %v, stamp %v", n.Path, n.Again, n.Stamp))
	}
	slices.Sort(out)
	return out
}

// Entries fail one by one, and a second try takes only them.
func TestProblemsAndRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		from, to, mend := troubled()
		m := New()
		defer m.Close()
		id := m.Start(order(from, to, "d"))
		check := func(trouble, done int, bytes int64, want ...string) {
			t.Helper()
			j := only(t, m, Done)
			if j.Trouble != trouble || j.Entries != 6 || j.EntriesDone != done || j.BytesDone != bytes {
				t.Errorf("%+v", j)
			}
			if got := said(j.Problems, to.news); !slices.Equal(got, want) {
				t.Errorf("%q, want %q", got, want)
			}
		}
		check(4, 2, 1, "d/.bad/f: its folder could not be made, left out false", "d/.bad: again false, stamp false",
			"d/.bad: name, left out false", "d/large: again false, stamp false", "d/large: no room, left out false",
			"d/ok: again false, stamp false", "d/pipe: special, left out true", "d: again false, stamp false",
			"d: again false, stamp true")
		if !slices.Equal(to.ended, []api.TransferEnd{{Upload: 7, Discard: true}}) {
			t.Errorf("%+v", to.ended)
		}
		mend()
		m.Retry(id)
		check(1, 5, 1<<30+1, "d/.bad/f: again true, stamp false", "d/.bad: again true, stamp false",
			"d/large: again true, stamp false", "d/pipe: special, left out true", "d: again false, stamp true")
		m.Remove(id)
		if len(m.Jobs()) != 0 {
			t.Error("the job is still there")
		}
	})
}

func TestStopWhileConnecting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := New()
		defer m.Close()
		o := order(&fakeSide{}, &fakeSide{}, "f")
		o.From.Open = func(ctx context.Context) (Side, error) { <-ctx.Done(); return nil, ctx.Err() }
		id := m.Start(o)
		only(t, m, Preparing)
		m.Stop(id)
		only(t, m, Stopped)
	})
}

func TestOlderServer(t *testing.T) {
	_, conn := clienttest.Start(t, nil, proto.CapTransfer)
	m := New()
	defer m.Close()
	o := order(&fakeSide{}, &fakeSide{}, "f")
	o.To.Open = func(context.Context) (Side, error) { return Over(conn) }
	m.Start(o)
	limit := time.After(time.Minute)
	for !m.Jobs()[0].State.Over() {
		select {
		case <-m.Wake():
		case <-limit:
			t.Fatal("the job does not end")
		}
	}
	var why *Error
	if j := m.Jobs()[0]; j.State != Failed || !errors.Is(j.Err, ErrOutdated) || !errors.As(j.Err, &why) || why.Machine != "b" {
		t.Errorf("%+v", j)
	}
}

// A line with a long way takes many parts at a time, a slow one few.
func TestPace(t *testing.T) {
	now := time.Now()
	run := func(p *pace, rounds int, took func(used int) time.Duration) {
		for range rounds {
			used := int(p.limit)
			for range used {
				if err := p.enter(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			start := now
			now = now.Add(took(used))
			for range used {
				p.leave(start, now)
			}
		}
	}
	far := newPace()
	run(far, 20, func(int) time.Duration { return time.Second })
	if far.limit != maxParts || far.part() != api.MaxTransferPart {
		t.Errorf("far: %v", far.limit)
	}
	slow := newPace()
	run(slow, 1, func(int) time.Duration { return 100 * time.Millisecond })
	run(slow, 100, func(used int) time.Duration { return time.Duration(used) * 100 * time.Millisecond })
	if slow.limit > 5 || slow.limit < minPace {
		t.Errorf("slow: %v", slow.limit)
	}
}
