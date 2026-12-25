package ui

import (
	"bytes"
	"regexp"
	"strings"
	"sync"
	"time"
)

// queryWait is how long an answer is awaited after the last query or answer.
const queryWait = 3 * time.Second

var queryPattern = regexp.MustCompile(`\x1b(?:\](?:[0-9]+;)+\?|\[\??[0-9;]*\$p|\[(?:1[468]t|\??6n|\?996n|>0?q|>?0?c|\?u)` +
	`|P\+q|_G[^\x1b]*a=q)`)

// queries counts what the terminal was asked and has not answered.
type queries struct {
	mu      sync.Mutex
	pending int
	until   time.Time
}

// sent notes the queries in what is written to the terminal.
func (q *queries) sent(b []byte, now time.Time) {
	n := len(queryPattern.FindAllIndex(b, -1))
	if n == 0 {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if !now.Before(q.until) {
		q.pending = 0
	}
	q.pending, q.until = q.pending+n, now.Add(queryWait)
}

// answered notes a whole sequence from the terminal, which may be a key.
func (q *queries) answered(seq []byte, now time.Time) {
	csi, ok := bytes.CutPrefix(seq, []byte("\x1b["))
	switch {
	case len(seq) < 3 || strings.HasPrefix(string(seq), "\x1bP>|qcrew-key;"):
		return
	case ok && (len(csi) == 0 || !bytes.ContainsRune([]byte("tycRn"), rune(csi[len(csi)-1])) && csi[0] != '?'):
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if ok && csi[0] == '?' && csi[len(csi)-1] == 'c' {
		q.pending = 0 // terminals answer in order, and this is asked last
	} else if q.pending > 0 {
		q.pending, q.until = q.pending-1, now.Add(queryWait)
	}
}

// open reports whether an answer is awaited.
func (q *queries) open(now time.Time) bool {
	if q == nil {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.pending > 0 && now.Before(q.until)
}
