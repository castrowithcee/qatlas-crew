package texts

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/textpatch"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const deadline = 20 * time.Second

func start(t *testing.T, lacks ...string) (*clienttest.Server, *Texts) {
	t.Helper()
	s, conn := clienttest.Start(t, func(s *state.Session) { s.NewSpace("one", "") }, lacks...)
	c, err := client.Attach(conn, api.Size{Cols: 80, Rows: 24}, "")
	if err != nil {
		t.Fatal(err)
	}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() { // the user interface
		defer close(stopped)
		for {
			select {
			case <-c.Wake():
				if c.Sync() != nil {
					return
				}
			case <-stop:
				return
			}
		}
	}()
	t.Cleanup(func() { close(stop); <-stopped; c.Close() })
	return s, New(c)
}

// store is a server for one file.
type store struct {
	mu      sync.Mutex
	text    string
	changes int // how many more times the file changes while it is read
	got     []byte
	closed  []uint64
	opened  uint64
	sizes   []int
}

func (f *store) serve(t *testing.T, s *clienttest.Server) {
	answer(t, s, f, api.MethodTextOpen, func(p api.FilesTextOpen) any {
		f.opened++
		out := api.FileTextOpened{FileContent: api.FileContent{Status: api.FileText, Revision: "r"}}
		out.Bytes, out.Data = len(f.text), []byte(f.text[:min(p.First, len(f.text))])
		if len(out.Data) < len(f.text) {
			out.Transfer = f.opened
		}
		return out
	})
	answer(t, s, f, api.MethodTextRead, func(p api.FilesTextRead) any {
		f.sizes = append(f.sizes, p.Size)
		changed := f.changes > 0
		f.changes = max(f.changes-1, 0)
		return api.FileTextPart{Data: []byte(f.text[p.Offset : p.Offset+p.Size]), Changed: changed}
	})
	answer(t, s, f, api.MethodTextSave, func(p api.FilesTextSave) any {
		f.opened, f.got = f.opened+1, p.Data
		if len(p.Data) == p.Size && !p.Draft {
			return api.FileTextSaved{Status: api.FileSaved}
		}
		return api.FileTextSaved{Status: api.FileOpen, Transfer: f.opened}
	})
	answer(t, s, f, api.MethodTextWrite, func(p api.FilesTextWrite) any {
		if p.Offset != len(f.got) || p.Transfer != f.opened {
			t.Errorf("part at %d after %d bytes", p.Offset, len(f.got))
		}
		f.got = append(f.got, p.Data...)
		return nil
	})
	answer(t, s, f, api.MethodTextCommit, func(api.FilesText) any { return api.FileTextSaved{Status: api.FileSaved, Revision: "new"} })
	answer(t, s, f, api.MethodTextClose, func(p api.FilesText) any { f.closed = append(f.closed, p.Transfer); return nil })
}

func answer[P any](t *testing.T, s *clienttest.Server, f *store, method string, fn func(P) any) {
	s.Answer(method, func(raw json.RawMessage) (any, string) {
		var p P
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Error(err)
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		return fn(p), ""
	})
}

func (f *store) waitClosed(t *testing.T, want ...uint64) {
	t.Helper()
	testutil.WaitFor(t, deadline, "the server to hear that a text is given up", func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return slices.Equal(f.closed, want)
	})
}

func TestReadInParts(t *testing.T) {
	s, x := start(t)
	f := &store{text: strings.Repeat("ä\r\n", 2<<20)}
	f.serve(t, s)
	var told []int
	got, err := x.Read(t.Context(), api.FilesTextOpen{}, func(done, total int) {
		if total != len(f.text) {
			t.Error(total)
		}
		told = append(told, done)
	})
	if err != nil || got.Text != f.text || got.Limit != MaxText {
		t.Fatalf("%d bytes, %v", len(got.Text), err)
	}
	if !slices.IsSorted(told) || told[0] != firstPart || told[len(told)-1] != len(f.text) {
		t.Errorf("progress %v", told)
	}
	if slices.Max(f.sizes) <= minPart || slices.Max(f.sizes) > api.MaxTextPart {
		t.Errorf("parts %v", f.sizes)
	}
}

func TestSaveInParts(t *testing.T) {
	s, x := start(t)
	f := &store{text: strings.Repeat("ä\r\n", 2<<20)}
	f.serve(t, s)
	var told []int
	saved, err := x.Save(t.Context(), Text{Text: f.text, Encoding: "utf-8"}, func(done, _ int) { told = append(told, done) })
	if err != nil || saved.Status != api.FileSaved || saved.Revision != "new" || string(f.got) != f.text || told[len(told)-1] != len(f.text) {
		t.Errorf("%+v %v, %d bytes", saved, err, len(f.got))
	}
	for _, text := range []string{"", "small"} {
		if saved, err = x.Save(t.Context(), Text{Text: text, Encoding: "utf-8"}, nil); err != nil || saved.Status != api.FileSaved || string(f.got) != text {
			t.Errorf("%q: %+v %v", text, saved, err)
		}
	}
	if _, err = x.Save(t.Context(), Text{Text: strings.Repeat("x", MaxText+1), Encoding: "utf-8"}, nil); !errors.Is(err, ErrTooLarge) {
		t.Error(err)
	}
}

func TestReadBeginsAnewWhenTheFileChanges(t *testing.T) {
	for changes, opened := range map[int]uint64{1: 2, 99: maxTries} { // at last it stays with one state
		s, x := start(t)
		f := &store{text: strings.Repeat("x", 3*firstPart), changes: changes}
		f.serve(t, s)
		got, err := x.Read(t.Context(), api.FilesTextOpen{}, nil)
		if err != nil || got.Text != f.text || f.opened != opened {
			t.Errorf("%d changes: opened %d times, %v", changes, f.opened, err)
		}
		f.waitClosed(t, []uint64{1, 2, 3}[:opened-1]...)
	}
	s, x := start(t)
	tries := 0
	s.Answer(api.MethodTextOpen, func(json.RawMessage) (any, string) { tries++; return api.FileTextOpened{Changed: true}, "" })
	if _, err := x.Read(t.Context(), api.FilesTextOpen{}, nil); !errors.Is(err, ErrChanging) || tries != maxTries {
		t.Errorf("%d tries, %v", tries, err)
	}
}

func TestCanceled(t *testing.T) {
	s, x := start(t)
	f := &store{text: strings.Repeat("x", 9*firstPart)}
	f.serve(t, s)
	stopAt := func(n int) (context.Context, Progress) {
		ctx, cancel := context.WithCancel(t.Context())
		return ctx, func(done, _ int) {
			if done >= n {
				cancel()
			}
		}
	}
	ctx, progress := stopAt(2 * firstPart)
	if _, err := x.Read(ctx, api.FilesTextOpen{}, progress); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	f.waitClosed(t, 1)
	ctx, progress = stopAt(len(f.text)) // all is there, but nobody has asked to save it
	if _, err := x.Save(ctx, Text{Text: f.text}, progress); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	f.waitClosed(t, 1, 2)
	if slices.Contains(clienttest.Methods(s.Requests()), api.MethodTextCommit) {
		t.Error("saved all the same")
	}

	// The answer that opens a text comes too late.
	asked, release := make(chan struct{}), make(chan struct{})
	s.Around(api.MethodTextOpen, func(was clienttest.Answer) clienttest.Answer {
		return func(p json.RawMessage) (any, string) { close(asked); <-release; return was(p) }
	})
	ctx, cancel := context.WithCancel(t.Context())
	go func() { <-asked; cancel() }()
	if _, err := x.Read(ctx, api.FilesTextOpen{}, nil); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	close(release)
	f.waitClosed(t, 1, 2, 3)
}

// Nothing of a text is sent before the part before it is answered, also not of another text.
func TestOnePartAtATime(t *testing.T) {
	s, x := start(t)
	f := &store{text: strings.Repeat("x", 20*firstPart)}
	f.serve(t, s)
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if got, err := x.Read(t.Context(), api.FilesTextOpen{}, nil); err != nil || got.Text != f.text {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	before := s.Received()
	s.Answer(api.MethodTextOpen, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
	ctx, cancel := context.WithCancel(t.Context())
	for range 3 {
		wg.Go(func() { _, _ = x.Read(ctx, api.FilesTextOpen{}, nil) })
	}
	testutil.WaitFor(t, deadline, "a request", func() bool { return s.Received() > before })
	cancel()
	wg.Wait()
	if n := s.Received() - before; n != 1 {
		t.Errorf("%d requests at once", n)
	}
	s.Close()
	if _, err := x.Read(t.Context(), api.FilesTextOpen{}, nil); !errors.Is(err, client.ErrClosed) {
		t.Errorf("after the end: %v", err)
	}
}

func TestOlderServer(t *testing.T) {
	s, x := start(t, proto.CapFilesText)
	s.Answer(api.MethodFilesRead, func(json.RawMessage) (any, string) {
		return api.FileContent{Status: api.FileTooLarge, Size: 2 << 20}, ""
	})
	s.Answer(api.MethodFilesWrite, func(json.RawMessage) (any, string) { return api.FileWritten{Status: api.FileSaved}, "" })
	s.Answer(api.MethodDraftWrite, func(json.RawMessage) (any, string) { return api.DraftStored{Available: true}, "" })
	s.Answer(api.MethodDraftRead, func(json.RawMessage) (any, string) { return api.Draft{Found: true, Text: "kept"}, "" })
	if got, err := x.Read(t.Context(), api.FilesTextOpen{}, nil); err != nil || got.Status != api.FileTooLarge || got.Limit != files.MaxRead {
		t.Errorf("%+v %v", got, err)
	}
	small, large := Text{Text: "small", Encoding: "utf-8"}, Text{Text: strings.Repeat("x", files.MaxRead+1), Encoding: "utf-8"}
	if got, err := x.Save(t.Context(), small, nil); err != nil || got.Status != api.FileSaved {
		t.Errorf("%+v %v", got, err)
	}
	if got, err := x.WriteDraft(t.Context(), small, "", nil); err != nil || !got.Available {
		t.Errorf("%+v %v", got, err)
	}
	_, saving := x.Save(t.Context(), large, nil)
	_, keeping := x.WriteDraft(t.Context(), large, "", nil)
	if !errors.Is(saving, ErrOutdated) || !errors.Is(keeping, ErrOutdated) {
		t.Errorf("%v, %v", saving, keeping)
	}
	draft, err := x.ReadDraft(t.Context(), api.FilesAt{}, nil)
	has, err2 := x.HasDraft(t.Context(), api.FilesAt{})
	if err != nil || err2 != nil || draft.Text != "kept" || !has {
		t.Errorf("%+v %v, %v %v", draft, err, has, err2)
	}
}

func TestDraftsSendOnlyWhatChanged(t *testing.T) {
	s, x := start(t)
	f := &store{}
	f.serve(t, s)
	kept := strings.Repeat("line\n", 400_000) // at the server
	var sent int
	answer(t, s, f, api.MethodDraftPatch, func(p api.DraftPatch) any {
		base, added := "", string(p.Data)
		if p.Base != "" {
			base = kept
		}
		if p.Transfer != 0 {
			added = string(f.got)
		}
		if p.Base != "" && p.Base != textpatch.Sum(base) {
			return api.DraftPatched{Unknown: true}
		}
		text, err := textpatch.Apply(base, p.Edits, added, MaxText)
		if err != nil || textpatch.Sum(text) != p.Sum {
			t.Error("another text:", err)
		}
		kept, sent = text, len(added)
		return api.DraftPatched{DraftStored: api.DraftStored{Available: true}}
	})
	known := kept
	for what, c := range []struct {
		text string
		most int
	}{{"x" + known + "y", 2}, {"x" + known + "yz", 1}, {strings.Repeat("other\n", 99_999), 99_999 * 6}} {
		got, err := x.WriteDraft(t.Context(), Text{Text: c.text}, known, nil)
		if err != nil || !got.Available || kept != c.text || sent > c.most {
			t.Errorf("%d: %+v %v, sent %d", what, got, err, sent)
		}
		known = c.text
	}
	if _, err := x.WriteDraft(t.Context(), Text{Text: "all of it"}, "what the server lacks", nil); err != nil || kept != "all of it" {
		t.Errorf("%q %v", kept, err)
	}
}

func TestAnswersWithoutSense(t *testing.T) {
	for name, parts := range map[string]api.TextParts{
		"no name": {Bytes: 9}, "too long": {Bytes: files.MaxTextUTF8 + 1, Transfer: 1}, "less than none": {Bytes: -1},
		"more than all": {Bytes: 1, Data: []byte("ab")}, "a name for nothing": {Transfer: 1}, "an empty part": {Bytes: 9, Transfer: 1},
	} {
		s, x := start(t)
		s.Answer(api.MethodTextOpen, func(json.RawMessage) (any, string) { return api.FileTextOpened{TextParts: parts}, "" })
		s.Answer(api.MethodTextRead, func(json.RawMessage) (any, string) { return api.FileTextPart{Data: []byte{}}, "" })
		s.Answer(api.MethodTextClose, func(json.RawMessage) (any, string) { return nil, "" })
		if _, err := x.Read(t.Context(), api.FilesTextOpen{}, nil); !errors.Is(err, errAnswer) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPace(t *testing.T) {
	// The time a part takes on a line with a round trip of 150 ms, by its size.
	on := func(perSecond int) (sizes []int) {
		p := newPace()
		for range 40 {
			sizes = append(sizes, p.size)
			p.took(150*time.Millisecond + time.Duration(p.size)*time.Second/time.Duration(perSecond))
		}
		return sizes
	}
	for speed, want := range map[int]int{100 << 20: maxPart, 1 << 20: 64 << 10, 10 << 10: minPart} {
		sizes := on(speed)
		if got := sizes[len(sizes)-1]; got < want || got > 2*want {
			t.Errorf("%d bytes a second: parts of %v", speed, sizes)
		}
		if slices.Min(sizes) < minPart || slices.Max(sizes) > maxPart {
			t.Errorf("parts of %v", sizes)
		}
	}
}
