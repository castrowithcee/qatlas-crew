// When an image goes to another machine follows herdr
// (src/client/clipboard_images.rs, src/client/mod.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/clipboard"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// imageReadLimit is how long input waits for a clipboard or a file that does
// not answer.
const imageReadLimit = 6 * time.Second

const imageTooLarge = "Not sent: the image is larger than 16 MiB"

// imagePaste is how an image of this machine gets to a program on another one.
type imagePaste struct {
	read    func() ([]byte, error) // from the clipboard
	reading bool
}

// sendsImages reports whether programs run on another machine, which cannot
// read the clipboard and the files of this one.
func (m *Model) sendsImages() bool { return m.side.Host != "" && m.client.TakesImages() }

// imageKey takes the key that pastes an image. Without one on the clipboard the
// program gets the key.
func (m *Model) imageKey(k hostKey) bool {
	if m.side.ImagePasteKey == nil || keyName(k.Key) != m.side.ImagePasteKey() || !m.sendsImages() {
		return false
	}
	if k.IsRepeat {
		return m.image.reading
	}
	to := m.toFocused
	if m.float != nil {
		to = m.toFloat
	}
	to(func(id state.ID) {
		m.readImage(imageRead{pane: id, key: k.Code, otherwise: func() { m.giveKey(id, k, false) }}, m.image.read)
	})
	return true
}

// pasteInto gives a paste to a pane. A terminal pastes nothing if there is only
// an image, and the path of a file that is dropped on it.
func (m *Model) pasteInto(id state.ID, text string) {
	r := imageRead{pane: id, otherwise: func() { m.pasteText(id, text) }}
	path, dropped := clipboard.DroppedImage(text)
	switch {
	case !m.sendsImages() || text != "" && !dropped:
		r.otherwise()
	case dropped:
		m.readImage(r, func() ([]byte, error) { return clipboard.ReadImageFile(path) })
	default:
		m.readImage(r, m.image.read)
	}
}

// imageRead is the outcome of looking for an image for a pane.
type imageRead struct {
	from      viewed // whose input waits
	pane      state.ID
	key       rune   // that asked for it, 0 for a paste
	otherwise func() // without an image
	data      []byte
	err       error
}

// readImage looks for an image. What the user types meanwhile waits, for it
// belongs behind what the program gets.
func (m *Model) readImage(r imageRead, read func() ([]byte, error)) {
	r.from = m.client
	r.from.Pause()
	m.image.reading = true
	m.later = append(m.later, func() tea.Msg {
		got := make(chan imageRead, 1)
		go func() {
			out := r
			out.data, out.err = read()
			got <- out
		}()
		select {
		case out := <-got:
			return out
		case <-time.After(imageReadLimit):
			r.err = clipboard.ErrNoImage
			return r
		}
	})
}

func (r imageRead) fire(m *Model) {
	if !r.from.still() { // it was meant for what the user no longer sees
		r.from.Resume(nil)
		return
	}
	m.image.reading = false
	switch {
	case errors.Is(r.err, clipboard.ErrTooLarge):
		m.hintRefused(imageTooLarge)
	case r.err != nil:
		m.client.Resume(r.otherwise)
		return
	default:
		m.hintSay("Sending the image")
		m.client.PasteImage(r.pane, r.data, func(err error) {
			if err != nil {
				m.hintRefused("Image not sent: " + reasonOf(err))
				return
			}
			m.hintSay("Image sent")
		})
	}
	if r.key != 0 {
		m.swallowed[r.key] = true // its release and repeats, the program got no press
	}
	m.client.Resume(nil)
}
