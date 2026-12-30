package files

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// An entry that the kit does not keep as a whole is unpacked from the start of the archive each time it is opened.
// It therefore stays open between the parts that another machine asks for, one after the other or nearly so.
const (
	// heldAbove is the size up to which the kit keeps an entry, see its archive.Cache.
	heldAbove = 16 << 20
	// maxHeld is how many entries of one folder stay open, as many files as a transfer has under way.
	maxHeld = 16
	// heldMemory bounds the content of them all that stays for parts that come late, maxWindow that of one.
	heldMemory = 64 << 20
	maxWindow  = 8 << 20
	heldStep   = 1 << 20
)

// heldIdle is how long an entry stays open without a part being asked for. A test lowers it.
var heldIdle = 10 * time.Second

// heldEntry is an entry of an archive that is open for more parts.
type heldEntry struct {
	key     string // the entry and its revision
	archive fs.FileInfo
	file    fsys.File
	// window holds the latest content read, from start on.
	start  int64
	window []byte
	served int64
	used   time.Time
}

// readHeld returns size bytes from offset on of the entry name of size length. The caller holds w.busy.
func (w *archiveWay) readHeld(ctx context.Context, key, name string, archive fs.FileInfo, length, offset int64, size int) ([]byte, error) {
	i := slices.IndexFunc(w.held, func(h *heldEntry) bool { return h.key == key })
	var h *heldEntry
	if i >= 0 {
		h = w.held[i]
		w.held = slices.Delete(w.held, i, i+1)
		if offset < h.start || !os.SameFile(h.archive, archive) {
			_ = h.file.Close()
			h = nil
		}
	}
	if h == nil {
		f, err := w.files.Open(ctx, name)
		if err != nil {
			return nil, err
		}
		h = &heldEntry{key: key, archive: archive, file: f}
		if len(w.held) == maxHeld {
			_ = w.held[0].file.Close()
			w.held = slices.Delete(w.held, 0, 1)
		}
	}
	data, err := h.part(ctx, length, offset, size, min(maxWindow, heldMemory/(len(w.held)+1)))
	h.served += int64(size)
	if err != nil || h.served >= length {
		_ = h.file.Close()
		return data, err
	}
	h.used = time.Now()
	w.held = append(w.held, h)
	if w.idle == nil {
		w.idle = time.AfterFunc(heldIdle, w.closeIdle)
	}
	return data, nil
}

// part reads on to offset+size and returns what is asked for, keeping at most limit bytes.
func (h *heldEntry) part(ctx context.Context, length, offset int64, size, limit int) ([]byte, error) {
	end := offset + int64(size)
	for h.start+int64(len(h.window)) < end {
		at := h.start + int64(len(h.window))
		step := make([]byte, min(heldStep, length-at))
		n, err := h.file.ReadAt(ctx, step, at)
		h.window = append(h.window, step[:n]...)
		if drop := len(h.window) - max(limit, size); drop > 0 {
			h.window = append(h.window[:0], h.window[drop:]...)
			h.start += int64(drop)
		}
		if err != nil && (!errors.Is(err, io.EOF) || n < len(step)) {
			return nil, err
		}
		if n == 0 {
			return nil, ErrChanged
		}
	}
	from := offset - h.start
	if from < 0 {
		return nil, ErrChanged // the part is larger than what is kept
	}
	return slices.Clone(h.window[from : from+int64(size)]), nil
}

// closeIdle closes the entries that nothing has been asked of for a while, and comes back for the others.
func (w *archiveWay) closeIdle() {
	w.busy <- struct{}{}
	defer func() { <-w.busy }()
	w.held = slices.DeleteFunc(w.held, func(h *heldEntry) bool {
		idle := time.Since(h.used) >= heldIdle
		if idle {
			_ = h.file.Close()
		}
		return idle
	})
	w.idle = nil
	if len(w.held) > 0 {
		w.idle = time.AfterFunc(heldIdle, w.closeIdle)
	}
}
