package files

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// inParts is what the imitated server knows of texts on their way.
type inParts struct {
	texts  map[uint64]string // what is read, and what has come of what is saved
	saves  map[uint64]api.FilesTextSave
	number uint64
	gate   chan struct{} // if set, a part past the first is answered only once the gate opens
	sent   int           // bytes of drafts
}

// shut keeps back all parts but the first until the gate opens, and counts as an answer under way until then.
func (d *disk) shut() (open func()) {
	gate := make(chan struct{})
	d.set(func() { d.gate = gate })
	return func() {
		d.set(func() { d.gate = nil })
		close(gate)
	}
}

func (d *disk) wait() {
	if d.gate != nil {
		<-d.gate
	}
}

func (d *disk) serveParts(s *clienttest.Server) {
	d.texts, d.saves = map[uint64]string{}, map[uint64]api.FilesTextSave{}
	s.Answer(api.MethodTextOpen, func(raw json.RawMessage) (any, string) { return d.textOpen(raw) })
	s.Answer(api.MethodTextRead, func(raw json.RawMessage) (any, string) {
		d.wait()
		p := decode[api.FilesTextRead](raw)
		return api.FileTextPart{Data: []byte(d.texts[p.Transfer][p.Offset : p.Offset+p.Size])}, ""
	})
	s.Answer(api.MethodTextClose, func(raw json.RawMessage) (any, string) {
		delete(d.texts, decode[api.FilesText](raw).Transfer)
		return nil, ""
	})
	s.Answer(api.MethodTextSave, func(raw json.RawMessage) (any, string) { return d.textSave(raw) })
	s.Answer(api.MethodTextWrite, func(raw json.RawMessage) (any, string) {
		d.wait()
		p := decode[api.FilesTextWrite](raw)
		d.texts[p.Transfer] += string(p.Data)
		return nil, ""
	})
	s.Answer(api.MethodTextCommit, func(raw json.RawMessage) (any, string) {
		id := decode[api.FilesText](raw).Transfer
		return d.textSaved(d.saves[id], d.texts[id]), ""
	})
	s.Answer(api.MethodDraftOpen, func(raw json.RawMessage) (any, string) {
		p := decode[api.DraftOpen](raw)
		w, ok := d.drafts[key(d.rootOf(p.FilesAt), p.Path)]
		out := api.DraftOpened{Draft: api.Draft{Available: true, Found: ok, Revision: w.Revision, Encoding: w.Encoding, EOL: w.EOL}}
		if ok && !p.Look {
			out.TextParts = d.firstPart(w.Text, p.First)
		}
		return out, ""
	})
	s.Answer(api.MethodDraftPatch, func(raw json.RawMessage) (any, string) { return d.draftPatch(raw) })
}

func (d *disk) firstPart(text string, first int) api.TextParts {
	out := api.TextParts{Bytes: len(text), Data: []byte(text[:min(first, len(text))])}
	if len(out.Data) < len(text) {
		d.number++
		d.texts[d.number], out.Transfer = text, d.number
	}
	return out
}

func (d *disk) textOpen(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesTextOpen](raw)
	root := d.rootOf(p.FilesAt)
	c, ok := d.files[key(root, p.Path)]
	if !ok {
		return nil, api.CodeNotFound
	}
	text := c.Text
	c.Root, c.Revision, c.Text = root, revisionOf(c), ""
	out := api.FileTextOpened{FileContent: c, Stamp: "stamp of " + c.Revision}
	if c.Revision == p.Revision {
		out.FileContent = api.FileContent{Root: root, Revision: c.Revision, Unchanged: true}
		return out, ""
	}
	out.TextParts = d.firstPart(text, p.First)
	return out, ""
}

func (d *disk) textSave(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesTextSave](raw)
	if !p.Draft && len(p.Data) == p.Size {
		return d.textSaved(p, string(p.Data)), ""
	}
	if c := d.files[key(d.rootOf(p.FilesAt), p.Path)]; !p.Draft && revisionOf(c) != p.Revision {
		return api.FileTextSaved{Status: api.FileChanged, Revision: revisionOf(c)}, ""
	}
	d.number++
	d.texts[d.number], d.saves[d.number] = "", p
	return api.FileTextSaved{Status: api.FileOpen, Transfer: d.number}, ""
}

func (d *disk) textSaved(p api.FilesTextSave, text string) api.FileTextSaved {
	raw, _ := json.Marshal(api.FilesWrite{FilesAt: p.FilesAt, Text: text, Revision: p.Revision, Encoding: p.Encoding,
		EOL: p.EOL, Sudo: p.Sudo})
	res, _ := d.write(raw)
	w := res.(api.FileWritten)
	return api.FileTextSaved{Root: w.Root, Status: w.Status, Revision: w.Revision}
}

func (d *disk) draftPatch(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.DraftPatch](raw)
	at := key(d.rootOf(p.FilesAt), p.Path)
	was, ok := d.drafts[at]
	if !ok {
		was.Text = d.files[at].Text
	}
	if p.Base == "" {
		was.Text = ""
	}
	added := string(p.Data) + d.texts[p.Transfer]
	d.sent += len(added)
	var now strings.Builder
	from := 0
	for _, e := range p.Edits {
		now.WriteString(was.Text[from:e.At] + added[:e.Add])
		from, added = e.At+e.Drop, added[e.Add:]
	}
	now.WriteString(was.Text[from:])
	if d.drafts == nil {
		d.drafts = map[string]api.DraftWrite{}
	}
	d.drafts[at] = api.DraftWrite{FilesAt: p.FilesAt, Text: now.String(), Revision: p.Revision, Encoding: p.Encoding, EOL: p.EOL}
	return api.DraftPatched{DraftStored: api.DraftStored{Available: true}}, ""
}

const (
	bigLog  = "big.log"
	bigSize = 1200 << 10
)

// lines is a text of at least size bytes whose lines all differ.
func lines(size int) string {
	var b strings.Builder
	for i := 1; b.Len() < size; i++ {
		fmt.Fprintf(&b, "entry %d of an invented log\n", i)
	}
	return b.String()
}

// bigDisk has a text that does not fit one answer.
func bigDisk() *disk {
	d := demo()
	d.folders[key(d.root, "")] = append(d.folders[key(d.root, "")], file(bigLog))
	d.files[key(d.root, bigLog)] = text(lines(bigSize))
	return d
}

func (d *disk) big() string { return d.files[key(d.root, bigLog)].Text }

// waitFor lets answers come until cond holds. Other than settle it does not wait for all that are open.
func (f *fixture) waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	testutil.WaitFor(t, deadline, what, func() bool { f.wake(); return cond() })
}
