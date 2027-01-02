package server

import (
	"sync"
	"time"
)

const (
	// maxTexts bounds the texts one connection has on their way, each of files.MaxTextUTF8 at most.
	maxTexts = 4
	// textPatience is how long a text waits for the next request. It is longer than a client takes to give up a line
	// that has gone silent.
	textPatience = 5 * time.Minute
)

// openText is a text on its way. The parts of it need no lock of the server.
type openText struct {
	root, path string
	elevated   bool // only sudo could read it

	// Of one that is read.
	text  string
	stamp string // of the file, empty if that is not looked at again

	// Of one that arrives. busy is for its data.
	save  *saving // nil for one that is read
	busy  sync.Mutex
	data  []byte
	timer *time.Timer
}

// saving is what becomes of a text that arrives.
type saving struct {
	size                    int
	revision, encoding, eol string
	sudo, draft             bool
}

// texts are those on their way on one connection, and go with it. The zero value is ready.
type texts struct {
	mu   sync.Mutex
	over bool
	last uint64
	open map[uint64]*openText
	// ends counts how often what only sudo could read was given up.
	ends int
}

// room refuses one text too many before there is any work with it.
func (x *texts) room() error {
	x.mu.Lock()
	defer x.mu.Unlock()
	if len(x.open) >= maxTexts {
		return invalid("too many texts are on their way")
	}
	return nil
}

func (x *texts) ended() int {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.ends
}

// add keeps one and returns its name. ends is what ended said before the text was read.
func (x *texts) add(one *openText, ends int) (uint64, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	switch {
	case x.over:
		return 0, errStopping
	case one.elevated && ends != x.ends:
		return 0, errSudoEnded
	case len(x.open) >= maxTexts:
		return 0, invalid("too many texts are on their way")
	case x.open == nil:
		x.open = map[uint64]*openText{}
	}
	x.last++
	x.keep(x.last, one)
	return x.last, nil
}

// keep is called with mu held.
func (x *texts) keep(id uint64, one *openText) {
	one.timer = time.AfterFunc(textPatience, func() { x.drop(id) })
	x.open[id] = one
}

// find returns the text for a request that saves or reads.
func (x *texts) find(id uint64, saves bool) (*openText, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	one := x.open[id]
	if one == nil || (one.save != nil) != saves {
		return nil, invalid("no such text is on its way")
	}
	one.timer.Reset(textPatience)
	return one, nil
}

// take is find for the last time.
func (x *texts) take(id uint64) (*openText, error) {
	one, err := x.find(id, true)
	if err == nil && !x.drop(id) {
		err = invalid("no such text is on its way")
	}
	return one, err
}

// back takes a text that was taken again, for one more try.
func (x *texts) back(id uint64, one *openText) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if !x.over && len(x.open) < maxTexts {
		x.keep(id, one)
	}
}

// drop forgets a text and reports whether it was there.
func (x *texts) drop(id uint64) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	one := x.open[id]
	if one != nil {
		one.timer.Stop()
		delete(x.open, id)
	}
	return one != nil
}

// dropElevated forgets what only sudo could read, as sudo has ended.
func (x *texts) dropElevated() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.ends++
	for id, one := range x.open {
		if one.elevated {
			one.timer.Stop()
			delete(x.open, id)
		}
	}
}

func (x *texts) close() {
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, one := range x.open {
		one.timer.Stop()
	}
	x.over, x.open = true, nil
}
