package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// jsonNode is a value of a JSON text with where it is, so that the text can be
// changed in one place without writing the rest anew.
type jsonNode struct {
	start, end int
	kind       byte // '{', '[' or 0
	items      []jsonItem
}

type jsonItem struct {
	key   string // of a member of an object
	start int    // of the key or else the value
	val   *jsonNode
}

func (n *jsonNode) get(key string) *jsonNode {
	if n.kind != '{' {
		return nil
	}
	for _, item := range n.items {
		if item.key == key {
			return item.val
		}
	}
	return nil
}

// parseJSON refuses what is not strict JSON, and objects with a key twice.
func parseJSON(data []byte) (*jsonNode, error) {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("not valid JSON: %w", err)
	}
	s := jsonScanner{data: data}
	return s.value()
}

// jsonScanner walks a text that is known to be valid.
type jsonScanner struct {
	data []byte
	at   int
}

const jsonSpace = " \t\r\n"

func (s *jsonScanner) skip(set string) {
	for s.at < len(s.data) && strings.IndexByte(set, s.data[s.at]) >= 0 {
		s.at++
	}
}

func (s *jsonScanner) text() {
	for s.at++; s.data[s.at] != '"'; s.at++ {
		if s.data[s.at] == '\\' {
			s.at++
		}
	}
	s.at++
}

func (s *jsonScanner) value() (*jsonNode, error) {
	s.skip(jsonSpace)
	n := &jsonNode{start: s.at}
	switch c := s.data[s.at]; c {
	case '{', '[':
		n.kind = c
		if err := s.container(n); err != nil {
			return nil, err
		}
	case '"':
		s.text()
	default:
		for s.at < len(s.data) && strings.IndexByte(jsonSpace+",]}", s.data[s.at]) < 0 {
			s.at++
		}
	}
	n.end = s.at
	return n, nil
}

func (s *jsonScanner) container(n *jsonNode) error {
	seen := map[string]bool{}
	for s.at++; ; {
		s.skip(jsonSpace + ",")
		if c := s.data[s.at]; c == '}' || c == ']' {
			s.at++
			return nil
		}
		item := jsonItem{start: s.at}
		if n.kind == '{' {
			s.text()
			if err := json.Unmarshal(s.data[item.start:s.at], &item.key); err != nil {
				return err
			}
			if seen[item.key] {
				return fmt.Errorf("the key %q is there twice", item.key)
			}
			seen[item.key] = true
			s.skip(jsonSpace + ":")
		}
		var err error
		if item.val, err = s.value(); err != nil {
			return err
		}
		n.items = append(n.items, item)
	}
}

// removeItem takes item i of n out, with the comma that belongs to it.
func removeItem(data []byte, n *jsonNode, i int) []byte {
	from, to := n.start+1, n.end-1
	switch {
	case len(n.items) == 1:
	case i == 0:
		from, to = n.items[0].start, n.items[1].start
	default:
		from, to = n.items[i-1].val.end, n.items[i].val.end
	}
	return slices.Concat(data[:from], data[to:])
}

// appendItem adds a value at the end of n, laid out like what is there.
func appendItem(data []byte, n *jsonNode, key string, value any) ([]byte, error) {
	eol := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		eol = "\r\n"
	}
	at, before, after, multiline := n.start+1, "", "", bytes.IndexByte(data, '\n') >= 0
	indent, unit := "", indentUnit(data)
	switch {
	case len(n.items) > 0:
		last := n.items[len(n.items)-1]
		space := string(data[len(bytes.TrimRight(data[:last.start], jsonSpace)):last.start])
		multiline = strings.Contains(space, "\n")
		indent = space[strings.LastIndexByte(space, '\n')+1:]
		at, before = last.val.end, ","+space
	case multiline:
		line := data[bytes.LastIndexByte(data[:n.start], '\n')+1 : n.start]
		outer := string(line[:len(line)-len(bytes.TrimLeft(line, " \t"))])
		indent = outer + unit
		before = eol + indent
		if n.end-n.start == 2 {
			after = eol + outer
		}
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if multiline {
		enc.SetIndent(indent, unit)
	}
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	text := strings.ReplaceAll(strings.TrimSuffix(out.String(), "\n"), "\n", eol)
	if key != "" {
		colon := ":"
		if multiline {
			colon = ": "
		}
		text = `"` + key + `"` + colon + text
	}
	return slices.Concat(data[:at], []byte(before+text+after), data[at:]), nil
}

// indentUnit is the indentation of the first indented line.
func indentUnit(data []byte) string {
	for _, line := range bytes.Split(data, []byte("\n")) {
		if rest := bytes.TrimLeft(line, " \t"); len(rest) > 0 && len(rest) < len(line) {
			return string(line[:len(line)-len(rest)])
		}
	}
	return "  "
}
