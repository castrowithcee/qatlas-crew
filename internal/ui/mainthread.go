package ui

import "sync/atomic"

// mainThread runs a program beside the calling goroutine, which meanwhile
// serves the calls that a system wants on its main thread. Binding the whole
// program to that thread would slow down every handover between goroutines.
type mainThread struct {
	calls   chan func()
	serving atomic.Bool
}

func newMainThread() *mainThread { return &mainThread{calls: make(chan func())} }

// serve returns when program does, with its error. A panic of the program goes
// on in the caller.
func (t *mainThread) serve(program func() error) error {
	type end struct {
		err      error
		panicked any
	}
	ended := make(chan end, 1)
	t.serving.Store(true)
	defer t.serving.Store(false)
	go func() {
		var e end
		defer func() {
			e.panicked = recover()
			ended <- e
		}()
		e.err = program()
	}()
	for {
		select {
		case f := <-t.calls:
			f()
		case e := <-ended:
			if e.panicked != nil {
				panic(e.panicked)
			}
			return e.err
		}
	}
}

// call runs f on the goroutine of serve and waits for it. Without a program
// being served the caller is that goroutine.
func (t *mainThread) call(f func()) {
	if !t.serving.Load() {
		f()
		return
	}
	done := make(chan struct{})
	t.calls <- func() {
		defer close(done)
		f()
	}
	<-done
}
