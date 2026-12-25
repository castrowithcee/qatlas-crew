package transfer

import (
	"context"
	"math"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const (
	// maxParts bounds the parts that all transfers together hold in memory, each of api.MaxTransferPart at most.
	maxParts = 32
	minPace  = 2
	// maxQueue is how much longer than at best a part may take. Beyond that parts only wait for each other on the
	// line, and so does everything else on it.
	maxQueue = 200 * time.Millisecond
	// slowPart is the size of a part when only few are on their way.
	slowPart = 64 << 10
)

// pace decides how many parts of a transfer are on their way: enough to fill a line with a long round trip, few on one
// that is slow.
type pace struct {
	mu    sync.Mutex
	limit float64
	used  int
	best  time.Duration
	cut   time.Time // when the limit was lowered last
	freed chan struct{}
}

func newPace() *pace { return &pace{limit: 8, best: math.MaxInt64, freed: make(chan struct{})} }

func (p *pace) enter(ctx context.Context) error {
	for {
		p.mu.Lock()
		if float64(p.used) < math.Floor(p.limit) {
			p.used++
			p.mu.Unlock()
			return nil
		}
		freed := p.freed
		p.mu.Unlock()
		select {
		case <-freed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// leave ends a part that began at start.
func (p *pace) leave(start, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	took := now.Sub(start)
	p.best = min(p.best, took)
	switch {
	case took <= p.best+maxQueue:
		if p.cut.IsZero() {
			p.limit++
		} else {
			p.limit += 1 / p.limit
		}
		p.limit = min(p.limit, maxParts)
	case start.After(p.cut): // those that were on their way at the last cut tell nothing new
		p.limit, p.cut = max(p.limit/2, minPace), now
	}
	p.used--
	close(p.freed)
	p.freed = make(chan struct{})
}

// part is how large a part may be now.
func (p *pace) part() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.limit < 2*minPace {
		return slowPart
	}
	return api.MaxTransferPart
}
