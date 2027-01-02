package files

import (
	"bytes"
	"encoding/binary"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	// MaxRead is the largest file that Read takes as text, and Save writes.
	MaxRead = 1 << 20
	// maxEncoded bounds the text as it travels: escaping in JSON makes it longer, and a frame holds 2 MiB.
	maxEncoded = 3 << 19
)

// Status says what reading a file gave.
type Status string

// What reading a file can give.
const (
	StatusText     Status = "text"
	StatusBinary   Status = "binary"
	StatusTooLarge Status = "too_large"
)

// Content is a file as it was read.
type Content struct {
	Status Status
	Text   string // UTF-8, without a byte order mark
	// Encoding of the file: utf-8, utf-8-bom, utf-16le or utf-16be.
	Encoding string
	// EOL says how the lines of Text end: EOLLF, EOLCRLF, EOLMixed, or empty without a line break. Text holds
	// the line breaks as the file has them; Save takes the same value back.
	EOL      string
	Size     int64
	Modified time.Time
	// Revision changes with the content. That of a file too large to read follows size and time.
	Revision string
	// Owner is the user the file belongs to, empty for the one who runs this process and where that is not known.
	Owner string
}

// Read reads the file rel, which may lie in an archive.
func (t *Tree) Read(rel string) (Content, error) {
	if archive, inner, ok := t.split(rel, false); ok {
		return t.readArchive(archive, inner)
	}
	f, info, err := t.open(rel, false)
	if err != nil {
		return Content{}, err
	}
	defer func() { _ = f.Close() }()
	v, err := versionOf(f, info, whole)
	if err != nil {
		return Content{}, err
	}
	return v.content(whole), nil
}

// content is the file as Read returns it.
func (v version) content(most bounds) Content {
	c := contentOf(v.data, v.info.Size(), v.info.ModTime(), v.revision, most)
	c.Owner = foreignOwner(v.info)
	return c
}

// contentOf is Content for a file with these bytes, none for one too large to read.
func contentOf(data []byte, size int64, modified time.Time, revision string, most bounds) Content {
	c := Content{Status: StatusTooLarge, Size: size, Modified: modified, Revision: revision}
	if data == nil {
		return c
	}
	c.Size = int64(len(data))
	text, encoding, ok := decode(data)
	if !ok {
		c.Status = StatusBinary
		return c
	}
	if most.fits(text) {
		c.Status, c.Text, c.Encoding, c.EOL = StatusText, text, encoding, eolOf(text)
	}
	return c
}

// decode turns the bytes of a text file into UTF-8. ok is false for a binary file.
func decode(data []byte) (text, encoding string, ok bool) {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		order, encoding = binary.LittleEndian, "utf-16le"
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		order, encoding = binary.BigEndian, "utf-16be"
	default:
		encoding = "utf-8"
		if rest, bom := bytes.CutPrefix(data, []byte("\uFEFF")); bom {
			data, encoding = rest, "utf-8-bom"
		}
		if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
			return "", "", false
		}
		return string(data), encoding, true
	}
	if len(data)%2 != 0 {
		return "", "", false
	}
	var out strings.Builder
	out.Grow(len(data) / 2)
	for i := 2; i < len(data); i += 2 {
		r := rune(order.Uint16(data[i:]))
		if utf16.IsSurrogate(r) && i+2 < len(data) {
			i += 2
			r = utf16.DecodeRune(r, rune(order.Uint16(data[i:])))
			if r == utf8.RuneError {
				return "", "", false // a lone surrogate: saving would change bytes
			}
		}
		if r == 0 || utf16.IsSurrogate(r) {
			return "", "", false
		}
		out.WriteRune(r)
	}
	return out.String(), encoding, true
}
