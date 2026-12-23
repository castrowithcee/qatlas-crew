package proto

import "encoding/binary"

// Limits of the hyperlinks of a screen frame. A cell beyond them is sent
// without its link.
const (
	MaxLinkLen   = 2048     // bytes of one address
	MaxLinks     = 1024     // different addresses
	MaxLinkBytes = 64 << 10 // bytes of all addresses
)

const (
	kindLinks = 0x80    // bit of the frame kind: a link table follows the status
	attrLink  = 1 << 15 // wire bit of a cell that names an entry of the table
)

// SafeLink reports whether an address may go to a terminal: short, and only
// printable ASCII, as OSC 8 asks. Addresses come from programs, so both sides
// check it.
func SafeLink(url string) bool {
	if url == "" || len(url) > MaxLinkLen {
		return false
	}
	for i := range len(url) {
		if url[i] < 0x20 || url[i] > 0x7e {
			return false
		}
	}
	return true
}

// linkTable collects the addresses of a frame in the order of first use. A nil
// table sends none.
type linkTable struct {
	index map[string]int
	list  []string
	bytes int
}

func (t *linkTable) add(url string) (int, bool) {
	if t == nil || url == "" {
		return 0, false
	}
	if i, ok := t.index[url]; ok {
		return i, true
	}
	if len(t.list) == MaxLinks || t.bytes+len(url) > MaxLinkBytes {
		return 0, false
	}
	if t.index == nil {
		t.index = map[string]int{}
	}
	t.index[url] = len(t.list)
	t.list = append(t.list, url)
	t.bytes += len(url)
	return len(t.list) - 1, true
}

func (t *linkTable) append(b []byte) []byte {
	b = binary.BigEndian.AppendUint16(b, uint16(len(t.list)))
	for _, url := range t.list {
		b = binary.BigEndian.AppendUint16(b, uint16(len(url)))
		b = append(b, url...)
	}
	return b
}

func (r *reader) linkTable() error {
	n := int(r.u16())
	if n == 0 || n > MaxLinks {
		return badScreen("%d links", n)
	}
	seen, total := map[string]bool{}, 0
	for range n {
		url := string(r.take(int(r.u16())))
		total += len(url)
		if r.bad || !SafeLink(url) || seen[url] || total > MaxLinkBytes {
			return badScreen("link table")
		}
		seen[url] = true
		r.links = append(r.links, url)
	}
	return nil
}

// link reads the reference of a cell. Entries are first used in table order, so
// that a frame has only one form.
func (r *reader) link() string {
	i := int(r.u16())
	if i > r.used || i >= len(r.links) {
		r.bad = true
		return ""
	}
	if i == r.used {
		r.used++
	}
	return r.links[i]
}
