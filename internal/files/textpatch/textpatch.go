// Package textpatch says what changed between two texts, so that only that has to travel.
package textpatch

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// ErrUnfit says that edits do not belong to the text, or make one that is too long.
var ErrUnfit = errors.New("the edits do not fit the text")

// block is how much two texts have to share in one place for an edit to end there. It is a power of two.
const block = 1 << 10

// Sum tells texts apart. For a file of UTF-8 without a byte order mark it is the revision of the file.
func Sum(text string) string {
	h := sha256.New()
	for buf := make([]byte, 32<<10); text != ""; {
		n := copy(buf, text)
		_, _ = h.Write(buf[:n])
		text = text[n:]
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// Diff returns the edits that make the text now from the text was, api.MaxTextEdits at most, and the bytes they add,
// one after the other. They may cut a character in two. They are not always the fewest.
func Diff(was, now string) (edits []api.TextEdit, added string) {
	start := samePrefix(was, now)
	was, now = was[start:], now[start:]
	end := sameSuffix(was, now)
	was, now = was[:len(was)-end], now[:len(now)-end]
	d := &diff{was: was, now: now, start: start}
	if len(was) >= 2*block && len(now) >= 2*block {
		d.scan()
	}
	d.edit(len(was), len(now))
	return d.edits, d.added.String()
}

func samePrefix(a, b string) (n int) {
	most := min(len(a), len(b))
	for n+block <= most && a[n:n+block] == b[n:n+block] {
		n += block
	}
	for n < most && a[n] == b[n] {
		n++
	}
	return n
}

func sameSuffix(a, b string) (n int) {
	most := min(len(a), len(b))
	for n+block <= most && a[len(a)-n-block:len(a)-n] == b[len(b)-n-block:len(b)-n] {
		n += block
	}
	for n < most && a[len(a)-n-1] == b[len(b)-n-1] {
		n++
	}
	return n
}

type diff struct {
	was, now string
	start    int // of both in the whole texts
	// What is before these is settled.
	wasAt, nowAt int
	edits        []api.TextEdit
	added        strings.Builder
}

// edit settles both texts up to where they go on alike.
func (d *diff) edit(was, now int) {
	if was > d.wasAt || now > d.nowAt {
		d.edits = append(d.edits, api.TextEdit{At: d.start + d.wasAt, Drop: was - d.wasAt, Add: now - d.nowAt})
		d.added.WriteString(d.now[d.nowAt:now])
	}
	d.wasAt, d.nowAt = was, now
}

// The hash of a block is a polynomial, which moves on by one byte at a time.
const prime = 0x100000001b3

func hash(s string) (h uint64) {
	for i := range len(s) {
		h = h*prime + uint64(s[i])
	}
	return h
}

// blocks are those of a text by their hash.
type blocks struct {
	text  string
	first map[uint64]int // number of the first one that counts, -1 for none
	next  []int          // the following one of the same hash
}

func blocksOf(text string) *blocks {
	count := len(text) / block
	b := &blocks{text: text, first: make(map[uint64]int, count), next: make([]int, count)}
	for i := count - 1; i >= 0; i-- {
		h := hash(text[i*block : (i+1)*block])
		b.next[i] = -1
		if later, ok := b.first[h]; ok {
			b.next[i] = later
		}
		b.first[h] = i
	}
	return b
}

// find returns where the first block that is like is, from on, -1 if there is none. from never goes back.
func (b *blocks) find(h uint64, is string, from int) int {
	i, ok := b.first[h]
	if !ok {
		return -1
	}
	for i >= 0 && i*block < from {
		i = b.next[i]
	}
	b.first[h] = i
	if i < 0 || b.text[i*block:(i+1)*block] != is {
		return -1
	}
	return i * block
}

// scan finds the blocks of the old text again in the new one, in their order.
func (d *diff) scan() {
	old := blocksOf(d.was)
	top := uint64(1)
	for range block - 1 {
		top *= prime
	}
	at, h := 0, hash(d.now[:block])
	for len(d.edits) < api.MaxTextEdits-1 {
		if was := old.find(h, d.now[at:at+block], d.wasAt); was >= 0 {
			d.meet(was, at)
			if at = d.nowAt; at+block > len(d.now) {
				return
			}
			h = hash(d.now[at : at+block])
			continue
		}
		if at+block == len(d.now) {
			return
		}
		h = (h-uint64(d.now[at])*top)*prime + uint64(d.now[at+block])
		at++
	}
}

// meet settles both texts up to the end of what is alike around was and now.
func (d *diff) meet(was, now int) {
	back := sameSuffix(d.was[d.wasAt:was], d.now[d.nowAt:now])
	d.edit(was-back, now-back)
	same := samePrefix(d.was[was:], d.now[now:])
	d.wasAt, d.nowAt = was+same, now+same
}

// Apply makes the edits of Diff in the text was. The result has most bytes at most. Nothing about the edits has to be
// true.
func Apply(was string, edits []api.TextEdit, added string, most int) (string, error) {
	size, at, rest := len(was), 0, len(added)
	for _, e := range edits {
		if e.At < at || e.At > len(was) || e.Drop < 0 || e.Drop > len(was)-e.At || e.Add < 0 || e.Add > rest {
			return "", ErrUnfit
		}
		at, rest, size = e.At+e.Drop, rest-e.Add, size-e.Drop+e.Add
	}
	if rest > 0 || size > most {
		return "", ErrUnfit
	}
	var out strings.Builder
	out.Grow(size)
	at = 0
	for _, e := range edits {
		out.WriteString(was[at:e.At])
		out.WriteString(added[:e.Add])
		at, added = e.At+e.Drop, added[e.Add:]
	}
	out.WriteString(was[at:])
	return out.String(), nil
}
