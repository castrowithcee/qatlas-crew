package files

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	// MaxRead is the largest file that is read as text.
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
}

// Read reads the file rel.
func (t *Tree) Read(rel string) (Content, error) {
	f, info, err := t.open(rel, false)
	if err != nil {
		return Content{}, err
	}
	defer func() { _ = f.Close() }()
	c := Content{Status: StatusTooLarge, Size: info.Size(), Modified: info.ModTime()}
	c.Revision = fmt.Sprintf("%d-%d", c.Size, c.Modified.UnixNano())
	if c.Size > MaxRead {
		return c, nil
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxRead+1))
	if err != nil {
		return Content{}, err
	}
	if len(data) > MaxRead { // it grew meanwhile
		return c, nil
	}
	sum := sha256.Sum256(data)
	c.Revision, c.Size = hex.EncodeToString(sum[:16]), int64(len(data))
	text, encoding, ok := decode(data)
	if !ok {
		c.Status = StatusBinary
		return c, nil
	}
	if wire, _ := json.Marshal(text); len(wire) <= maxEncoded {
		c.Status, c.Text, c.Encoding, c.EOL = StatusText, text, encoding, eolOf(text)
	}
	return c, nil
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
	units := make([]uint16, len(data)/2-1)
	for i := range units {
		units[i] = order.Uint16(data[2*i+2:])
		if units[i] == 0 {
			return "", "", false
		}
	}
	runes := utf16.Decode(units)
	if !slices.Equal(utf16.Encode(runes), units) { // a lone surrogate: saving would change bytes
		return "", "", false
	}
	return string(runes), encoding, true
}
