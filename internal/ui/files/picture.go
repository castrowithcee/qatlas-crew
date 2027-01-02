package files

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"io/fs"

	"github.com/castrowithcee/qatlas-kit/picture"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/remotefs"
)

const (
	doStopPicture = "files.picture.stop"
	doLoadPicture = "files.picture.load"

	// headBytes is enough to know format and size, also behind the EXIF data of most photos.
	headBytes = 64 << 10
)

type mediaProblem int

const (
	noProblem mediaProblem = iota
	damagedPicture
	hugePicture
	unreadPicture
)

// media is what is known of a file that may be a picture.
type media struct {
	revision string // of the document it is about
	size     int64
	info     picture.Info
	img      image.Image // what shows, also the one before while the next loads
	current  bool        // img is that of revision
	looked   bool        // the start of the file has been read
	none     bool        // it is no picture
	stopped  bool        // the user ended the loading
	problem  mediaProblem
	why      string // of unreadPicture
	fetch    *ownFetch
}

func (m *media) stopFetch() {
	if m.fetch != nil {
		m.fetch.stop()
		m.fetch = nil
	}
}

// mayBeMedia reports a document that shows no text, although the file may be read.
func (f *File) mayBeMedia(d *document) bool {
	status := d.content.Status
	return d.message != "" && d.revision != "" && !d.sudo && !d.content.ReadOnly && !f.Editing() && f.blame == nil &&
		(status == api.FileBinary || status == api.FileTooLarge)
}

func (f *File) dropMedia() {
	if f.media != nil {
		f.media.stopFetch()
		f.media = nil
	}
	f.releasePicture()
}

func (f *File) releasePicture() {
	if f.pic != nil {
		f.pic.Release()
		f.pic = nil
	}
}

// drawsPictures reports that the terminal shows images, and takes the area for one.
func (f *File) drawsPictures() bool {
	if f.pic == nil && f.shown {
		f.pic = f.host.NewPicture()
	}
	return f.pic != nil && f.pic.Available()
}

// syncMedia loads what the document calls for, also again once the file has changed.
func (f *File) syncMedia() {
	d := f.doc
	if !f.mayBeMedia(d) {
		f.dropMedia()
		return
	}
	m := f.media
	if m == nil || m.revision != d.revision {
		next := &media{revision: d.revision, size: d.content.Size}
		if m != nil {
			m.stopFetch()
			next.img, next.info, next.stopped = m.img, m.info, m.stopped
		}
		m, f.media = next, next
	}
	if !f.shown || m.fetch != nil || m.none || m.stopped || m.problem != noProblem {
		return
	}
	if whole := f.drawsPictures(); !m.looked || whole && !m.current {
		f.fetchPicture(m, whole)
	}
}

// pictureRead is what came of reading a picture.
type pictureRead struct {
	info    picture.Info
	img     image.Image
	none    bool
	problem mediaProblem
}

// fetchPicture reads format and size, and with whole the image.
func (f *File) fetchPicture(m *media, whole bool) {
	open, ok := f.host.OwnReader()
	if !ok {
		return // "Binary file." stays
	}
	var got pictureRead
	m.fetch = f.fetchOwn(open, func(ctx context.Context, o *ownFetch, r io.Reader, size int64) (err error) {
		got, err = readPicture(ctx, o, r, size, whole)
		return err
	}, func(o *ownFetch, err error) {
		if f.media != m || m.fetch != o {
			return
		}
		m.fetch = nil
		f.tookPicture(m, got, whole, err)
		f.syncMedia()
	})
}

// readPicture tells by the content, never by the name.
func readPicture(ctx context.Context, o *ownFetch, r io.Reader, size int64, whole bool) (out pictureRead, err error) {
	head := make([]byte, headBytes)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return out, err
	}
	head = head[:n]
	info, err := picture.Peek(head, picture.Limits{})
	if errors.Is(err, picture.ErrNotImage) {
		return pictureRead{none: true}, nil
	}
	o.known.Store(true)
	out.info = info
	switch {
	case errors.Is(err, picture.ErrTooLarge) || size > picture.DefaultMaxBytes:
		out.problem = hugePicture
		return out, nil
	case !whole:
		return out, nil
	}
	img, info, err := picture.Decode(ctx, io.MultiReader(bytes.NewReader(head), r), picture.Limits{})
	switch {
	case errors.Is(err, picture.ErrDamaged) || errors.Is(err, picture.ErrNotImage):
		out.problem = damagedPicture
	case errors.Is(err, picture.ErrTooLarge):
		out.problem = hugePicture
	case err != nil:
		return out, err
	default:
		out.img, out.info = img, info
	}
	return out, nil
}

func (f *File) tookPicture(m *media, got pictureRead, whole bool, err error) {
	switch {
	case errors.Is(err, remotefs.ErrOutdated):
		m.none = true
	case errors.Is(err, client.ErrClosed):
		return // the next connection loads it
	case err != nil:
		m.problem, m.why = unreadPicture, pictureFailure(err)
	default:
		m.looked, m.none, m.problem, m.info = true, got.none, got.problem, got.info
		if whole {
			m.img, m.current = got.img, got.img != nil
		}
	}
	if m.none || m.problem != noProblem {
		m.img, m.current = nil, false
	}
}

func pictureFailure(err error) string {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "Could not read the file: your rights are not enough."
	case errors.Is(err, remotefs.ErrChanged):
		return "Could not read the file: it changed while it was read."
	case errors.Is(err, fs.ErrNotExist):
		return "Could not read the file: it is gone, or a link that leads out of its folder."
	}
	return "Could not read the file: " + reason(err) + "."
}

// doPicture runs the buttons in the middle of the area, but for the preview.
func (f *File) doPicture(id string) bool {
	switch id {
	case doStopPicture:
		f.stopPicture()
	case doLoadPicture:
		f.loadPictureAgain()
	default:
		return false
	}
	return true
}

// stopPicture ends the loading the user sees, and reports whether there was one.
func (f *File) stopPicture() bool {
	m := f.media
	if m == nil || m.fetch == nil || !f.showsMedia() {
		return false
	}
	m.stopFetch()
	m.stopped = true
	return true
}

func (f *File) loadPictureAgain() {
	if m := f.media; m != nil && (m.stopped || m.problem == unreadPicture) {
		m.stopped, m.problem, m.looked, m.current = false, noProblem, false, false
		f.syncMedia()
	}
}

// Reconnect implements ui.Reconnector. A picture on its way over the old connection is loaded again.
func (f *File) Reconnect(c *client.Client) {
	f.base.Reconnect(c)
	if f.media != nil {
		f.media.stopFetch()
	}
}
