package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// parts returns the parts of images among requests, and the other methods.
func parts(t *testing.T, requests []clienttest.Request) (out []api.PanePasteImage, others []string) {
	t.Helper()
	for _, r := range requests {
		if r.Method != api.MethodPanePasteImage {
			others = append(others, r.Method)
			continue
		}
		var p api.PanePasteImage
		if err := json.Unmarshal([]byte(r.Params), &p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out, others
}

func TestPasteImageInParts(t *testing.T) {
	s, c := attach(t, oneSpace)
	image := make([]byte, 5*uploadPart+7)
	for i := range image {
		image[i] = byte(i % 251)
	}
	pane := c.Focused()
	var ended []error
	done := func(err error) { ended = append(ended, err) }
	c.PasteImage(pane, image, done)
	c.PasteImage(pane, []byte("second"), done)
	// Input does not wait for the image: only the window is before it.
	c.Send(api.MethodPaneKey, api.PaneKey{Pane: pane, Key: api.Key{Rune: 'x'}})
	testutil.WaitFor(t, deadline, "both images", func() bool {
		if err := c.Sync(); err != nil {
			t.Fatal(err)
		}
		return len(ended) == 2
	})
	requests := s.Requests()
	if at := slices.Index(clienttest.Methods(requests), api.MethodPaneKey); at != uploadWindow {
		t.Errorf("the key came after %d parts", at)
	}
	list, _ := parts(t, requests)
	var got []byte
	for _, p := range list[:len(list)-1] {
		if p.Pane != pane || p.Size != len(image) || p.Offset != len(got) {
			t.Errorf("part at %d of %d for %s after %d bytes", p.Offset, p.Size, p.Pane, len(got))
		}
		got = append(got, p.Data...)
	}
	last := list[len(list)-1]
	if !bytes.Equal(got, image) || last.Offset != 0 || string(last.Data) != "second" {
		t.Errorf("%d of %d bytes, then %+v", len(got), len(image), last)
	}
	if ended[0] != nil || ended[1] != nil {
		t.Error(ended)
	}
}

func TestPasteImageRefused(t *testing.T) {
	s, c := attach(t, oneSpace)
	s.Refuse(api.MethodPanePasteImage, api.CodeInvalid)
	var ended []error
	done := func(err error) { ended = append(ended, err) }
	c.PasteImage(c.Focused(), make([]byte, 9*uploadPart), done)
	settle(t, c)
	if list, _ := parts(t, s.Requests()); len(list) != uploadWindow {
		t.Errorf("%d parts were sent", len(list))
	}
	var e *proto.Error
	if len(ended) != 1 || !errors.As(ended[0], &e) || e.Code != api.CodeInvalid {
		t.Errorf("ended with %v", ended)
	}
	s.Answer(api.MethodPanePasteImage, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
	ended = nil
	for range maxUploads + 1 {
		c.PasteImage(c.Focused(), []byte("x"), done)
	}
	if len(ended) != 1 || !errors.Is(ended[0], errUploads) {
		t.Errorf("ended with %v", ended)
	}
}

func TestPauseHoldsInOrder(t *testing.T) {
	_, c := attach(t, oneSpace)
	settle(t, c)
	var got []string
	say := func(s string) func() { return func() { got = append(got, s) } }
	c.Ordered(say("before"))
	c.Pause()
	c.Ordered(say("a"))
	c.Ordered(say("b"))
	settle(t, c)
	if !slices.Equal(got, []string{"before"}) {
		t.Errorf("held back nothing: %q", got)
	}
	c.Resume(say("first"))
	c.Ordered(say("after"))
	if !slices.Equal(got, []string{"before", "first", "a", "b", "after"}) {
		t.Errorf("got %q", got)
	}
}

func TestKeepScript(t *testing.T) {
	s, c := attach(t, oneSpace)
	var got []api.ScriptKeep
	s.Answer(api.MethodScriptKeep, func(raw json.RawMessage) (any, string) {
		var p api.ScriptKeep
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Error(err)
		}
		got = append(got, p)
		if p.Offset+len(p.Data) < p.Size {
			return api.ScriptKept{}, ""
		}
		return api.ScriptKept{Path: "/there/" + p.Name}, ""
	})
	var paths []string
	done := func(path string, err error) {
		if err != nil {
			t.Error(err)
		}
		paths = append(paths, path)
	}
	c.KeepScript("large.sh", make([]byte, 2*uploadPart+1), done)
	c.KeepScript("empty.sh", nil, done)
	testutil.WaitFor(t, deadline, "both scripts", func() bool { return c.Sync() == nil && len(paths) == 2 })
	if !slices.Equal(paths, []string{"/there/large.sh", "/there/empty.sh"}) {
		t.Errorf("they lie in %q", paths)
	}
	if len(got) != 4 || len(got[2].Data) != 1 || got[3].Name != "empty.sh" || got[3].Size != 0 {
		t.Errorf("sent %d parts", len(got))
	}
}
