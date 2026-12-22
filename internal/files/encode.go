package files

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// How the lines of a text end.
const (
	EOLLF   = "lf"
	EOLCRLF = "crlf"
	// EOLMixed is a text with both. It is written as it is given, so who edits it keeps the line breaks.
	EOLMixed = "mixed"
)

var (
	// ErrText refuses a text that would not be read back as the same text.
	ErrText = errors.New("the text is not valid for a text file")
	// ErrTooLarge refuses a text that is larger than what Read takes.
	ErrTooLarge = errors.New("the text is too large")
)

// eolOf says how the lines of text end.
func eolOf(text string) string {
	crlf := strings.Count(text, "\r\n")
	switch lf := strings.Count(text, "\n") - crlf; {
	case crlf > 0 && lf > 0:
		return EOLMixed
	case crlf > 0:
		return EOLCRLF
	case lf > 0:
		return EOLLF
	}
	return ""
}

// encode turns text into the bytes of a file. With EOLLF or EOLCRLF every line break becomes that one; with
// EOLMixed or nothing the text stays as it is.
func encode(text, encoding, eol string) ([]byte, error) {
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return nil, ErrText
	}
	switch eol {
	case EOLLF:
		text = strings.ReplaceAll(text, "\r\n", "\n")
	case EOLCRLF:
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	case EOLMixed, "":
	default:
		return nil, ErrText
	}
	if wire, _ := json.Marshal(text); len(wire) > maxEncoded {
		return nil, ErrTooLarge
	}
	var data []byte
	switch encoding {
	case "utf-8":
		data = []byte(text)
	case "utf-8-bom":
		data = []byte("\uFEFF" + text)
	case "utf-16le":
		data = encodeUTF16(binary.LittleEndian, text)
	case "utf-16be":
		data = encodeUTF16(binary.BigEndian, text)
	default:
		return nil, ErrText
	}
	if len(data) > MaxRead {
		return nil, ErrTooLarge
	}
	return data, nil
}

func encodeUTF16(order binary.ByteOrder, text string) []byte {
	units := utf16.Encode([]rune("\uFEFF" + text))
	data := make([]byte, 2*len(units))
	for i, u := range units {
		order.PutUint16(data[2*i:], u)
	}
	return data
}
