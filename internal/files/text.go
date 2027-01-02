package files

import (
	"encoding/json"
	"errors"
	"io/fs"
)

const (
	// MaxText is the largest file that ReadText takes as text, and SaveText writes.
	MaxText = 20 << 20
	// MaxTextUTF8 is the longest text of such a file: two bytes of UTF-16 can be three of UTF-8.
	MaxTextUTF8 = MaxText / 2 * 3
)

// bounds says how large a text may be, and how it is read.
type bounds struct {
	file int // bytes of the file
	wire int // bytes of the text as JSON, 0 for any
	// steady notices a file that is written to while it is read.
	steady bool
}

var (
	whole   = bounds{file: MaxRead, wire: maxEncoded} // a text that travels as a whole
	inParts = bounds{file: MaxText, steady: true}
)

func (b bounds) fits(text string) bool {
	if b.wire == 0 {
		return true
	}
	wire, _ := json.Marshal(text)
	return len(wire) <= b.wire
}

// ReadText is Read for files up to MaxText. The error is ErrChanged if the file was written to meanwhile. In an
// archive it takes no more than Read.
func (t *Tree) ReadText(rel string) (Content, error) {
	if archive, inner, ok := t.split(rel, false); ok {
		return t.readArchive(archive, inner)
	}
	f, info, err := t.open(rel, false)
	if err != nil {
		return Content{}, err
	}
	defer func() { _ = f.Close() }()
	v, err := versionOf(f, info, inParts)
	if err != nil {
		return Content{}, err
	}
	if v.torn {
		return Content{}, ErrChanged
	}
	return v.content(inParts), nil
}

// Stamp changes whenever the file rel is written. It is cheap, and weaker than Content.Revision.
func (t *Tree) Stamp(rel string) (string, error) {
	name, err := Check(rel)
	if err != nil {
		return "", err
	}
	info, err := t.root.Stat(name)
	if err != nil {
		return "", err
	}
	return sizeAndTime(info), nil
}

// Stamp is that of the file when it was read.
func (c Content) Stamp() string { return stamp(c.Size, c.Modified) }

// SaveText is Save for files up to MaxText and a revision of ReadText.
func (t *Tree) SaveText(rel string, e Edit) (Saved, error) { return save(t, rel, e, inParts) }

// Savable says what SaveText would find, before the text is there. It changes nothing.
func (t *Tree) Savable(rel, revision string) (Saved, error) {
	name, now, err := t.look(rel, inParts)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Saved{Changed: true}, nil
	case err != nil:
		return Saved{}, err
	case now.revision != revision:
		return Saved{Changed: true, Revision: now.revision}, nil
	}
	return Saved{Revision: revision}, t.writable(name, now.info)
}

// ReadText is Tree.ReadText below the folder root.
func (e *Elevated) ReadText(root, rel string) (Content, error) { return e.read(root, rel, inParts) }

// SaveText is Save for files up to MaxText and a revision of ReadText.
func (e *Elevated) SaveText(root, rel string, edit Edit) (Saved, error) {
	return e.save(root, rel, edit, inParts)
}

// Stamp is Tree.Stamp below the folder root.
func (e *Elevated) Stamp(root, rel string) (string, error) {
	t := elevatedTree{e.client, root}
	name, err := resolve(t, rel)
	if err != nil {
		return "", serviceError(err)
	}
	info, err := t.Lstat(name)
	if err != nil {
		return "", serviceError(err)
	}
	return sizeAndTime(info), nil
}
