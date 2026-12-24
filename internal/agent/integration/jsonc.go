package integration

import (
	"bytes"
	"errors"
	"slices"
)

// The settings of OpenCode are JSON with comments and trailing commas. They are
// read with both blanked out, which keeps every offset, and changed in the
// original bytes.

// parseJSONC returns where the values of data are.
func parseJSONC(data []byte) (*jsonNode, error) {
	plain := bytes.Clone(data)
	comma, last := -1, byte(0)
	for at := 0; at < len(plain); at++ {
		end, comment, err := jsoncToken(data, at)
		if err != nil {
			return nil, err
		}
		if comment {
			for i := at; i < end; i++ {
				if plain[i] != '\n' && plain[i] != '\r' {
					plain[i] = ' '
				}
			}
		} else if c := data[at]; bytes.IndexByte([]byte(jsonSpace), c) < 0 {
			// A comma that follows a value and closes a list goes.
			if (c == ']' || c == '}') && comma >= 0 {
				plain[comma] = ' '
			}
			comma = -1
			if c == ',' && bytes.IndexByte([]byte("[{,:"), last) < 0 {
				comma = at
			}
			last = c
		}
		at = end - 1
	}
	return parseJSON(plain)
}

// jsoncToken returns where the comment, string or byte at ends.
func jsoncToken(data []byte, at int) (end int, comment bool, err error) {
	rest := data[at:]
	switch {
	case bytes.HasPrefix(rest, []byte("//")):
		if n := bytes.IndexByte(rest, '\n'); n >= 0 {
			return at + n, true, nil
		}
		return len(data), true, nil
	case bytes.HasPrefix(rest, []byte("/*")):
		n := bytes.Index(rest[2:], []byte("*/"))
		if n < 0 {
			return 0, false, errors.New("not valid JSON: a comment has no end")
		}
		return at + n + 4, true, nil
	case rest[0] == '"':
		for i := 1; i < len(rest); i++ {
			switch rest[i] {
			case '\\':
				i++
			case '"':
				return at + i + 1, false, nil
			}
		}
		return len(data), false, nil // the parser says what is wrong
	}
	return at + 1, false, nil
}

// skipTrivia returns where the next byte that is no space or comment is.
func skipTrivia(data []byte, at int) int {
	for at < len(data) {
		end, comment, err := jsoncToken(data, at)
		if err != nil || !comment && bytes.IndexByte([]byte(jsonSpace), data[at]) < 0 {
			break
		}
		at = end
	}
	return at
}

// endOfLine returns where the line that goes on at ends, or the bracket that
// comes first on it.
func endOfLine(data []byte, at int) int {
	for at < len(data) && bytes.IndexByte([]byte("\r\n]}"), data[at]) < 0 {
		end, _, err := jsoncToken(data, at)
		if err != nil {
			break
		}
		at = end
	}
	return at
}

func blank(b []byte) bool { return len(bytes.TrimLeft(b, " \t\r")) == 0 }

func lineStart(data []byte, at int) int { return bytes.LastIndexByte(data[:at], '\n') + 1 }

// insertItem adds text as the last item of n, laid out like the others.
func insertItem(data []byte, n *jsonNode, text string) []byte {
	eol := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		eol = "\r\n"
	}
	if len(n.items) == 0 {
		if !bytes.ContainsRune(data[n.start:n.end], '\n') {
			return slices.Insert(data, n.start+1, []byte(text)...)
		}
		line := data[lineStart(data, n.start):n.start]
		indent := string(line[:len(line)-len(bytes.TrimLeft(line, " \t"))]) + indentUnit(data)
		return slices.Insert(data, n.start+1, []byte(eol+indent+text)...)
	}
	last := n.items[len(n.items)-1]
	indent := data[lineStart(data, last.start):last.start]
	if !blank(indent) {
		return slices.Insert(data, last.val.end, []byte(", "+text)...)
	}
	after := skipTrivia(data, last.val.end)
	trailing := data[after] == ','
	added, from := eol+string(indent)+text, last.val.end
	if trailing {
		added, from = added+",", after+1
	}
	data = slices.Insert(data, endOfLine(data, from), []byte(added)...)
	if !trailing {
		data = slices.Insert(data, last.val.end, ',')
	}
	return data
}

// cutText takes data[from:to] out, with its line if nothing else is on it.
func cutText(data []byte, from, to int) []byte {
	start, end := lineStart(data, from), bytes.IndexByte(data[to:], '\n')
	if start > 0 && end >= 0 && blank(data[start:from]) && blank(data[to:to+end]) {
		return slices.Delete(data, start, to+end+1)
	}
	return slices.Delete(data, from, to)
}

// cutItem takes item i of n out, with one comma. Comments stay.
func cutItem(data []byte, n *jsonNode, i int) []byte {
	start, end := n.items[i].start, n.items[i].val.end
	if after := skipTrivia(data, end); data[after] == ',' {
		data = slices.Delete(data, after, after+1)
		if !blank(data[lineStart(data, start):start]) {
			for end < len(data) && (data[end] == ' ' || data[end] == '\t') {
				end++
			}
		}
	} else if i > 0 {
		comma := skipTrivia(data, n.items[i-1].val.end)
		if len(bytes.TrimLeft(data[comma+1:start], jsonSpace)) == 0 {
			return slices.Delete(data, comma, end)
		}
		data = slices.Delete(data, comma, comma+1)
		start, end = start-1, end-1
	}
	return cutText(data, start, end)
}
