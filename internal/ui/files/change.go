package files

import (
	"cmp"
	"fmt"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// change is one action on some entries, whose answer has an E for each. It goes without sudo first. What only lacks
// the rights then goes on with sudo, for which it asks at most once.
type change[E any] struct {
	area  *Area
	verb  string // such as "Move", for the question about sudo
	root  string
	paths []string
	// send makes the request for the entries which of paths. undo names what the first request has done.
	send  func(which []int, sudo bool, undo string, done func(answers []E, undo string, err error))
	lacks func(E) bool
	// done gets the change once it is over, also if only a part of it is done.
	done func(*change[E])

	client  *client.Client // the one that makes the change
	entries []E
	rooted  []bool // which of them were answered with sudo
	undo    string
	err     error  // nothing is done
	why     string // sudo did not help, "" also if the user gave up
}

// start begins the change, with sudo if it goes on with the answer to a question of a part that had it.
func (c *change[E]) start(sudo bool) {
	c.client = c.area.client
	c.rooted = make([]bool, len(c.paths))
	all := make([]int, len(c.paths))
	for i := range all {
		all[i] = i
	}
	if sudo {
		c.goOn(all, false)
		return
	}
	c.send(all, false, "", func(answers []E, undo string, err error) {
		left := all
		if c.err = err; err == nil {
			c.entries, c.undo, left = answers, undo, nil
			for i, e := range answers[:min(len(answers), len(all))] {
				if c.lacks != nil && c.lacks(e) {
					left = append(left, i)
				}
			}
		} else if codeOf(err) != api.CodeNoRights {
			left = nil
		}
		if len(left) == 0 {
			c.done(c)
			return
		}
		c.ask(left)
	})
}

// about names the entries at paths.
func (c *change[E]) about(paths []string) string {
	if len(paths) == 1 {
		return c.verb + " " + under(c.root, paths[0])
	}
	return fmt.Sprintf("%s %d entries in %s", c.verb, len(paths), c.root)
}

func (c *change[E]) ask(which []int) {
	c.area.host.WithSudo(ui.Unlock{
		About: c.about(only(c.paths, which)), Verb: c.verb,
		Wanted: func() bool { return c.area.shown },
		Run:    func(fresh bool) { c.goOn(which, fresh) },
		Fail:   func(why string) { c.why = why; c.done(c) },
	})
}

// goOn sends the entries which with sudo.
func (c *change[E]) goOn(which []int, fresh bool) {
	c.send(which, true, c.undo, func(answers []E, undo string, err error) {
		switch {
		case !fresh && codeOf(err) == api.CodeSudoClosed:
			if c.client.Sudo.Open = false; c.entries == nil {
				c.err = cmp.Or(c.err, err)
			}
			c.ask(which)
			return
		case err != nil && c.entries == nil:
			c.err = err
		case err != nil:
			c.why = reason(err)
		default:
			if c.err = nil; c.entries == nil {
				c.entries = make([]E, len(c.paths))
			}
			for n, i := range which[:min(len(which), len(answers))] {
				c.entries[i], c.rooted[i] = answers[n], true
			}
			c.undo = cmp.Or(undo, c.undo)
		}
		c.done(c)
	})
}

// problem says why nothing was done, "" if something was.
func (c *change[E]) problem() string {
	if c.err == nil {
		return ""
	}
	switch codeOf(c.err) {
	case api.CodeUnknownMethod:
		c.area.host.Outdated("Changing several entries at once")
	case api.CodeNoRights:
		return "Not done, " + cmp.Or(c.why, "your rights are not enough") + ": " + c.about(c.paths)
	case api.CodeSudoClosed:
		return "Not done, " + cmp.Or(c.why, reason(c.err)) + ": " + c.about(c.paths)
	}
	return "Could not do that: " + manyFailure(c.err) + "."
}

// ended says above the list why nothing was done, and reports whether something was.
func (c *change[E]) ended(p *place) bool {
	why := c.problem()
	c.area.tell(p, why)
	return why == ""
}

// unhelped is a line about sudo below the entries that are left, if there is something to say.
func (c *change[E]) unhelped(left []string) []string {
	if len(left) == 0 || c.why == "" {
		return left
	}
	return append([]string{"Sudo did not help: " + c.why}, left...)
}

// only are those of all with the indexes which.
func only[T any](all []T, which []int) []T {
	out := make([]T, len(which))
	for n, i := range which {
		out[n] = all[i]
	}
	return out
}

// act makes a change of one entry and reads the folder again.
func act[T any](a *Area, p *place, verb string, at api.FilesAt, method string, params func(sudo bool) any, done func(T)) {
	c := &change[T]{area: a, verb: verb, root: at.Root, paths: []string{at.Path}}
	c.send = func(_ []int, sudo bool, _ string, done func([]T, string, error)) {
		direct(a, method, params(sudo), func(out T, err error) { done([]T{out}, "", err) })
	}
	c.done = func(c *change[T]) {
		if c.ended(p) {
			done(c.entries[0])
			a.refresh(p)
		}
	}
	c.start(false)
}
