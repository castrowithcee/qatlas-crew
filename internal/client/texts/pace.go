package texts

import "time"

const (
	minPart = 32 << 10
	maxPart = 512 << 10
	// firstPart is the part that comes with the answer that opens a text.
	firstPart = minPart
	// A key waits behind the part that is on the line, so a part should not take longer than maxOnLine.
	maxOnLine = 80 * time.Millisecond
)

// pace decides how large the next part is.
type pace struct {
	size int
	best time.Duration // the shortest time of a part, mostly the round trip
}

func newPace() *pace { return &pace{size: minPart} }

// took takes the time from sending the last part to its answer.
func (p *pace) took(d time.Duration) {
	if p.best == 0 || d < p.best {
		p.best = d
	}
	switch onLine := d - p.best; {
	case onLine > maxOnLine:
		p.size = max(p.size/2, minPart)
	case onLine < maxOnLine/2:
		p.size = min(p.size*2, maxPart)
	}
}
