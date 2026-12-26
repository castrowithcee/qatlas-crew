package transfer

import (
	"context"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const (
	// maxBatch bounds the small files that travel as one part.
	maxBatch = 200
	// maxOpen bounds the larger files under way in all transfers together, below what a server allows on one connection.
	maxOpen = 16
	// discardTimeout is how long to wait for the target to give up a file.
	discardTimeout = 5 * time.Second
)

// copying is one try of a job.
type copying struct {
	*job
	ends
	ctx  context.Context // ends with the first error that is not about a single entry
	fail context.CancelCauseFunc
	pace *pace
	work sync.WaitGroup
	lost map[key]bool // folders that could not be made

	mu sync.Mutex // guards job.done
}

func (j *job) copy(ctx context.Context, e ends, all []*entry) error {
	c := &copying{job: j, ends: e, pace: newPace(), lost: map[key]bool{}}
	c.ctx, c.fail = context.WithCancelCause(ctx)
	c.change(func() { c.broken = map[key]bool{} })
	defer c.fail(nil)
	var folders, rest []*entry
	for _, one := range all {
		switch {
		case one.Path == "" && one.Reason != "" && len(c.moves) > 0 && c.before(one):
			// Its original has gone, but the answer was lost.
		case one.Kind == api.FileKindDir:
			folders = append(folders, one)
		case one.Reason != "" || one.Kind == api.FileKindOther:
			j.problem(one, one.Reason)
		default:
			rest = append(rest, one)
		}
	}
	c.folders(folders)
	c.files(rest)
	c.work.Wait()
	if c.ctx.Err() == nil {
		c.stamp()
	}
	if c.ctx.Err() != nil {
		return context.Cause(c.ctx)
	}
	return nil
}

// above is the folder that holds e, none for one of the paths of the order.
func (e *entry) above() (key, bool) {
	if e.Path == "" {
		return key{}, false
	}
	return key{e.Index, e.Path[:max(strings.LastIndexByte(e.Path, '/'), 0)]}, true
}

// at is the path of e at the target, which refuses one that a source has made up to leave its item.
func (c *copying) at(e *entry) string {
	if e.Path == "" {
		return c.items[e.Index].name
	}
	return c.items[e.Index].name + "/" + e.Path
}

// arrival is how e is made at the target.
func (c *copying) arrival(e *entry) api.TransferNew {
	it := c.items[e.Index]
	n := api.TransferNew{Path: c.at(e), Kind: e.Kind, Size: e.Size, Modified: e.Modified, Mode: e.Mode, Target: e.Target,
		Replace: it.replace && !e.twin, Again: c.tried}
	if c.Order.Move {
		n.Again = c.tried && !e.twin // which would be taken for the other one
		n.Mode &= 0o700              // until it is handed over
		if e.Kind == api.FileKindFile {
			n.Source = &api.TransferSource{Path: path.Join(it.path, e.Path), Revision: e.Revision, Former: c.formerOf(e)}
		}
	}
	return n
}

// copied notes that e is at the target.
func (c *copying) copied(e *entry, o api.TransferOutcome) {
	c.mu.Lock()
	c.done[e.key()] = true
	if c.Order.Move {
		c.moves[e.key()] = c.handed(e, o.Made)
		c.former[e.key()] = o.Copy
	}
	c.mu.Unlock()
	c.progress(func() {
		c.EntriesDone++
		c.BytesDone += e.Size - e.counted
	})
}

// before reports whether an earlier try has copied e.
func (c *copying) before(e *entry) bool {
	c.mu.Lock()
	done := c.done[e.key()]
	c.mu.Unlock()
	if done {
		c.progress(func() {
			c.EntriesDone++
			c.BytesDone += e.Size
		})
	}
	return done
}

// failed notes why e is not at the target.
func (c *copying) failed(e *entry, reason string) {
	c.progress(func() { c.BytesDone, e.counted = c.BytesDone-e.counted, 0 })
	c.problem(e, reason)
}

// took notes what became of e.
func (c *copying) took(e *entry, o api.TransferOutcome) {
	if o.Status == api.TransferDone {
		c.copied(e, o)
	} else {
		c.failed(e, o.Reason)
	}
}

// put makes entries at the target. Without an outcome for each the transfer has failed.
func (c *copying) put(all []api.TransferNew) []api.TransferOutcome {
	got, err := c.to.Put(c.ctx, api.TransferPut{FilesAt: c.target, Entries: all})
	if err == nil && len(got.Entries) != len(all) {
		err = errAnswer
	}
	if err != nil {
		c.fail(blame(c.Order.To, err))
		return nil
	}
	return got.Entries
}

// folders makes all folders, in their order, before anything goes into them.
func (c *copying) folders(all []*entry) {
	var batch []*entry
	var news []api.TransferNew
	text := 0
	send := func() {
		if len(news) == 0 || c.ctx.Err() != nil {
			return
		}
		for i, o := range c.put(news) {
			e := batch[i]
			c.note(e, news[i].Path, o)
			if o.Status != api.TransferDone {
				c.lost[e.key()] = true
			}
			if o.Status == api.TransferDone && e.Reason != "" { // it is there, but not all that belongs into it
				c.failed(e, e.Reason)
			} else {
				c.took(e, o)
			}
		}
		batch, news, text = nil, nil, 0
	}
	for _, e := range all {
		if c.orphan(e) || e.Reason == "" && c.before(e) {
			continue
		}
		n := c.arrival(e)
		if len(news) == api.MaxTransferEntries || text+len(n.Path) > api.MaxTransferPart {
			send()
		}
		batch, news, text = append(batch, e), append(news, n), text+len(n.Path)
	}
	send()
}

// note keeps a new folder for stamp, also one whose making an earlier try was not told of.
func (c *copying) note(e *entry, at string, o api.TransferOutcome) {
	made := o.Made || o.Status == api.TransferDone && c.tried && !c.items[e.Index].replace &&
		!slices.ContainsFunc(c.made, func(f folder) bool { return f.key == e.key() })
	if made && e.Modified != 0 {
		c.made = append(c.made, folder{e.key(), api.TransferNew{Path: at, Kind: e.Kind, Modified: e.Modified, Mode: e.Mode, Stamp: true}})
	}
}

// orphan reports whether the folder of e could not be made.
func (c *copying) orphan(e *entry) bool {
	above, ok := e.above()
	if !ok || !c.lost[above] {
		return false
	}
	if e.Kind == api.FileKindDir {
		c.lost[e.key()] = true
	}
	c.failed(e, "its folder could not be made")
	return true
}

// folder is a new folder and what it still gets.
type folder struct {
	key   key
	stamp api.TransferNew
}

// stamp gives the new folders their times and rights, now that nothing more goes into them. One that lacks something
// gets its rights with the try that completes it, as they may keep out what is missing.
func (c *copying) stamp() {
	var later []folder
	slices.Reverse(c.made) // what a folder holds comes before it
	for part := range slices.Chunk(c.made, api.MaxTransferEntries) {
		news := make([]api.TransferNew, len(part))
		for i, f := range part {
			news[i] = f.stamp
			switch {
			case c.Order.Move: // they come with the handing over
				news[i].Mode = 0
			case c.broken[f.key]:
				news[i].Mode = 0
				later = append(later, f)
			}
		}
		if c.put(news) == nil {
			return
		}
	}
	c.made = later
}

// batch is a part of small files and links.
type batch struct {
	entries []*entry
	news    []api.TransferNew
	bytes   int64
}

// files copies files and links, many at a time. Small ones share a part, so that they do not wait for one round trip
// each.
func (c *copying) files(all []*entry) {
	var b batch
	send := func() bool {
		if len(b.entries) == 0 {
			return true
		}
		one := b
		b = batch{}
		return c.part(func() { c.small(one) })
	}
	for _, e := range all {
		if c.orphan(e) || c.before(e) {
			continue
		}
		n := c.arrival(e)
		size := e.Size + int64(len(n.Path)+len(n.Target))
		limit := int64(c.pace.part())
		if c.Order.Move { // nothing of it goes over the line
			limit = api.MaxTransferPart
		}
		if size > limit {
			if !c.large(e, n) {
				return
			}
			continue
		}
		if len(b.entries) == maxBatch || b.bytes+size > limit {
			if !send() {
				return
			}
		}
		b.entries, b.news, b.bytes = append(b.entries, e), append(b.news, n), b.bytes+size
	}
	send()
}

// part runs fn as soon as the line and the memory have room for one more part. It reports false if the transfer is
// over.
func (c *copying) part(fn func()) bool {
	if c.pace.enter(c.ctx) != nil {
		return false
	}
	select {
	case c.m.memory <- struct{}{}:
	case <-c.ctx.Done():
		return false
	}
	c.work.Go(func() {
		start := time.Now()
		fn()
		<-c.m.memory
		c.pace.leave(start, time.Now())
	})
	return true
}

func (c *copying) read(wanted []api.TransferWanted) []api.TransferData {
	got, err := c.from.Read(c.ctx, api.TransferRead{FilesAt: c.source, Parts: wanted})
	if err == nil && len(got.Parts) != len(wanted) {
		err = errAnswer
	}
	for i, p := range got.Parts {
		if err == nil && p.Status == api.TransferDone && !p.Zeros && len(p.Data) != wanted[i].Size {
			err = errAnswer
		}
	}
	if err != nil {
		c.fail(blame(c.Order.From, err))
		return nil
	}
	return got.Parts
}

func (c *copying) wanted(e *entry, offset int64, size int) api.TransferWanted {
	return api.TransferWanted{Path: path.Join(c.items[e.Index].path, e.Path), Revision: e.Revision, Offset: offset, Size: size}
}

// small copies a batch.
func (c *copying) small(b batch) {
	var wanted []api.TransferWanted
	for _, e := range b.entries {
		if e.Kind == api.FileKindFile && !c.Order.Move {
			wanted = append(wanted, c.wanted(e, 0, int(e.Size)))
		}
	}
	var contents []api.TransferData
	if len(wanted) > 0 {
		if contents = c.read(wanted); contents == nil {
			return
		}
	}
	entries, news := b.entries[:0], b.news[:0]
	for i, e := range b.entries {
		n := b.news[i]
		if e.Kind == api.FileKindFile && !c.Order.Move {
			got := contents[0]
			contents = contents[1:]
			if got.Status != api.TransferDone {
				c.failed(e, got.Reason)
				continue
			}
			n.Data, n.Zeros = got.Data, got.Zeros
		}
		entries, news = append(entries, e), append(news, n)
	}
	if len(news) == 0 {
		return
	}
	for i, o := range c.put(news) {
		c.took(entries[i], o)
	}
}

// large copies one file in parts, beside others. It reports false if the transfer is over.
func (c *copying) large(e *entry, n api.TransferNew) bool {
	select {
	case c.m.open <- struct{}{}:
	case <-c.ctx.Done():
		return false
	}
	c.work.Go(func() {
		defer func() { <-c.m.open }()
		got := c.put([]api.TransferNew{n})
		switch {
		case got == nil:
		case got[0].Status == api.TransferOpen:
			c.parts(e, got[0].Upload)
		default:
			c.took(e, got[0])
		}
	})
	return true
}

// file is a large file on its way.
type file struct {
	*copying
	e      *entry
	upload uint64
	parts  sync.WaitGroup

	mu     sync.Mutex
	broken string // why it is given up
}

func (f *file) giveUp(reason string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.broken == "" {
		f.broken = reason
	}
}

func (f *file) givenUp() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.broken
}

func (c *copying) parts(e *entry, upload uint64) {
	f := &file{copying: c, e: e, upload: upload}
	for offset := int64(0); offset < e.Size && f.givenUp() == ""; {
		part := c.pace.part()
		if c.Order.Move {
			part = api.MaxTransferOwn
		}
		at, size := offset, int(min(int64(part), e.Size-offset))
		offset += int64(size)
		f.parts.Add(1)
		if !c.part(func() { defer f.parts.Done(); f.carry(at, size) }) {
			f.parts.Done()
			break
		}
	}
	f.parts.Wait()
	reason := f.givenUp()
	if reason != "" || c.ctx.Err() != nil {
		// Also for a transfer that was stopped: others may still use the connection.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.ctx), discardTimeout)
		defer cancel()
		_, _ = c.to.End(ctx, api.TransferEnd{Upload: upload, Discard: true})
		if reason != "" {
			c.failed(e, reason)
		}
		return
	}
	if o, ok := f.answered(c.to.End(c.ctx, api.TransferEnd{Upload: upload})); ok {
		c.took(e, o)
	}
}

// answered makes the refusal of a request an outcome of the file. Any other error ends the transfer.
func (f *file) answered(o api.TransferOutcome, err error) (api.TransferOutcome, bool) {
	if err == nil {
		return o, true
	}
	if reason, ok := refused(err); ok {
		return api.TransferOutcome{Status: api.TransferFailed, Reason: reason}, true
	}
	f.fail(blame(f.Order.To, err))
	return o, false
}

// carry brings one part from the source to the target.
func (f *file) carry(offset int64, size int) {
	if f.givenUp() != "" {
		return
	}
	part := api.TransferPart{Upload: f.upload, Offset: offset}
	if f.Order.Move {
		part.Size = int64(size)
	} else {
		got := f.read([]api.TransferWanted{f.wanted(f.e, offset, size)})
		if got == nil {
			return
		}
		if got[0].Status != api.TransferDone {
			f.giveUp(got[0].Reason)
			return
		}
		if part.Data = got[0].Data; got[0].Zeros {
			part.Zeros = int64(size)
		}
	}
	o, ok := f.answered(f.to.Part(f.ctx, part))
	switch {
	case !ok:
	case o.Status != api.TransferDone:
		f.giveUp(o.Reason)
	default:
		f.progress(func() {
			f.e.counted += int64(size)
			f.BytesDone += int64(size)
		})
	}
}
