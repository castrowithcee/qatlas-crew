package transfer

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// moving is a machine with the folder d, which holds a, large and sub/b, and the file f.
func moving() *fakeSide {
	s := &fakeSide{keep: map[string]string{}}
	s.list = func(p api.TransferList) (api.TransferListed, error) {
		out := api.TransferListed{Root: "/"}
		for i, top := range p.Paths {
			if top == "f" {
				out.Entries = append(out.Entries, api.TransferEntry{Index: i, Kind: api.FileKindFile, Size: 3, Revision: "f"})
				continue
			}
			for _, e := range []api.TransferEntry{{Kind: api.FileKindDir}, {Path: "a", Kind: api.FileKindFile, Size: 3, Revision: "a"},
				{Path: "l", Kind: api.FileKindLink, Target: "a"}, {Path: "sub", Kind: api.FileKindDir},
				{Path: "sub/b", Kind: api.FileKindFile, Size: 3, Revision: "b"}} {
				e.Index = i
				out.Entries = append(out.Entries, e)
			}
		}
		return out, nil
	}
	s.read = func(api.TransferRead) (api.TransferContents, error) { panic("the content went through the client") }
	s.put = func(e api.TransferNew) api.TransferOutcome {
		return api.TransferOutcome{Status: api.TransferDone, Made: e.Kind == api.FileKindDir, Copy: "copy of " + e.Path}
	}
	return s
}

func move(s *fakeSide, paths ...string) Order {
	p := Place{Machine: "a", Name: "a", Open: s.open, At: api.FilesAt{Root: "/", Path: "into"}}
	return Order{From: p, To: p, Paths: paths, Move: true}
}

func (f *fakeSide) removed() (out []string) {
	for _, e := range f.gone {
		out = append(out, e.Path)
	}
	return out
}

func TestMoveRemovesWhatIsCopied(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, m := moving(), New()
		defer m.Close()
		s.taken = map[string]string{"f": api.FileKindFile}
		id := m.Start(move(s, "d", "f"))
		only(t, m, Asking)
		m.Answer(id, KeepBoth)
		j := only(t, m, Done)
		if want := []string{"f", "d/sub/b", "d/sub", "d/l", "d/a", "d"}; !slices.Equal(s.removed(), want) {
			t.Errorf("removed %q", s.removed())
		}
		if want := []Moved{{"f", "into/f 2"}, {"d", "into/d"}}; !slices.Equal(j.Moved, want) || j.Trouble != 0 {
			t.Errorf("%+v", j)
		}
		if b, d := s.gone[1], s.gone[5]; b.To != "d/sub/b" || b.Revision != "b" || !d.Made || s.gone[3].Target != "a" || s.gone[0].To != "f 2" {
			t.Errorf("%+v", s.gone)
		}
	})
}

// Nothing is removed of a folder that is not complete at the target, and nothing at all of what is skipped.
func TestMoveKeepsWhatIsNotComplete(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, m := moving(), New()
		defer m.Close()
		put, full := s.put, true
		s.put = func(e api.TransferNew) api.TransferOutcome {
			if full && e.Path == "d/sub/b" {
				return api.TransferOutcome{Status: api.TransferFailed, Reason: "no room"}
			}
			return put(e)
		}
		s.taken = map[string]string{"x": api.FileKindDir}
		id := m.Start(move(s, "d", "f", "x"))
		only(t, m, Asking)
		m.Answer(id, Skip)
		if j := only(t, m, Done); !slices.Equal(s.removed(), []string{"f"}) || j.Trouble != 1 || len(j.Moved) != 1 {
			t.Errorf("removed %q, %+v", s.removed(), j)
		}
		full, s.gone = false, nil
		m.Retry(id)
		if j := only(t, m, Done); len(s.gone) != 5 || !slices.Equal(j.Moved, []Moved{{"d", "into/d"}}) {
			t.Errorf("removed %q, %+v", s.removed(), j)
		}
		if d := s.gone[4]; d.Path != "d" || !d.Made {
			t.Errorf("a folder of the first try: %+v", d)
		}
	})
}

// What was changed after it was copied is copied again, and what is gone although nobody said so has arrived.
func TestMoveAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, m := moving(), New()
		defer m.Close()
		s.stale = "d/a"
		id := m.Start(move(s, "d", "f"))
		if j := only(t, m, Done); j.Trouble != 1 || !slices.Equal(j.Moved, []Moved{{"f", "into/f"}}) {
			t.Errorf("%+v", j)
		}
		s.stale, s.news, s.gone = "", nil, nil
		list := s.list
		s.list = func(p api.TransferList) (api.TransferListed, error) {
			out, err := list(p)
			out.Entries = slices.DeleteFunc(out.Entries, func(e api.TransferEntry) bool { return e.Path == "l" || e.Path == "sub/b" })
			out.Entries[1].Revision = "a2"
			return out, err
		}
		m.Retry(id)
		j := only(t, m, Done)
		if len(s.news) != 1 || s.news[0].Path != "d/a" || *s.news[0].Source != (api.TransferSource{Path: "d/a", Revision: "a2", Former: "copy of d/a"}) {
			t.Errorf("made %+v", s.news)
		}
		if !slices.Equal(j.Moved, []Moved{{"d", "into/d"}}) || j.Trouble != 0 {
			t.Errorf("%+v", j)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		s, m := moving(), New()
		defer m.Close()
		s.broken = errors.New("no answer")
		id := m.Start(move(s, "f"))
		only(t, m, Failed)
		s.broken = nil
		s.list = func(api.TransferList) (api.TransferListed, error) {
			return api.TransferListed{Root: "/", Entries: []api.TransferEntry{{Kind: api.FileKindOther, Reason: "no such file"}}}, nil
		}
		m.Retry(id)
		if j := only(t, m, Done); j.Trouble != 0 || len(j.Moved) != 1 {
			t.Errorf("%+v", j)
		}
	})
}

// Until it is handed over nobody else can read a copy.
func TestMovedCopiesArePrivateAtFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, m := moving(), New()
		defer m.Close()
		s.list = func(api.TransferList) (api.TransferListed, error) {
			return api.TransferListed{Root: "/", Entries: []api.TransferEntry{{Kind: api.FileKindDir, Mode: 0o775},
				{Path: "a", Kind: api.FileKindFile, Mode: 0o664, Size: 1}}}, nil
		}
		m.Start(move(s, "d"))
		only(t, m, Done)
		if len(s.news) != 2 || s.news[0].Mode != 0o700 || s.news[1].Mode != 0o600 {
			t.Errorf("%+v", s.news)
		}
	})
}

func TestMoveNamesTheOriginalThatStays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, m := moving(), New()
		defer m.Close()
		s.keep = map[string]string{"d/sub/b": "it changed after it was copied", "d/sub": "not empty", "d": "not empty"}
		m.Start(move(s, "d"))
		j := only(t, m, Done)
		want := []Problem{{Path: "d/sub/b", Reason: "copied, but the original stays: it changed after it was copied"}}
		if !slices.Equal(j.Problems, want) || j.Trouble != 1 || len(j.Moved) != 0 {
			t.Errorf("%+v", j)
		}
	})
}
