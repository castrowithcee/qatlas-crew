package compare

import (
	"context"
	"errors"
	"math"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-kit/checksum"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/treediff"
)

// batch is how many files are compared before their verdicts show.
const batch = 64

func filtered(entries []treediff.Entry, limit int, of []treediff.State) (some []treediff.Entry, total int) {
	for _, e := range entries {
		if slices.Contains(of, e.State) {
			if len(some) < limit {
				some = append(some, e)
			}
			total++
		}
	}
	return some, total
}

// check compares the files whose size is the same and whose time is not. treediff.Comparison.Check would read all files
// of the same size, also those that count as the same. Those count as Maybe until both machines said that they can read
// them.
func (c *Comparison) check(ctx context.Context, views [2]view) error {
	all, _ := c.diff.Entries(math.MaxInt, treediff.Same, treediff.Maybe, treediff.Different, treediff.OnlyLeft,
		treediff.OnlyRight, treediff.Unread)
	var open, same []int
	c.mu.Lock()
	c.entries, c.counts, c.state = append([]treediff.Entry{}, all...), c.diff.Status().Counts, Checking
	for i, e := range c.entries {
		switch {
		case e.State == treediff.Maybe:
			open = append(open, i)
			c.bytes += e.Sizes[treediff.Left] + e.Sizes[treediff.Right]
		case e.State == treediff.Same && e.Files():
			same = append(same, i)
			c.entries[i].State = treediff.Maybe
			c.counts[treediff.Same]--
			c.counts[treediff.Maybe]++
		}
	}
	c.mu.Unlock()
	ctx, end := fsys.AsOne(ctx)
	defer end()
	for some := range slices.Chunk(same, batch) {
		errs, err := c.readable(ctx, views, some)
		if err != nil {
			return err
		}
		c.judgeReadable(some, errs)
	}
	for some := range slices.Chunk(open, batch) {
		sums, err := c.sums(ctx, views, some)
		if err != nil {
			return err
		}
		c.judge(some, sums)
	}
	return nil
}

// paths are those of the entries at these places, as the views take them.
func (c *Comparison) paths(some []int) []string {
	out := make([]string, len(some))
	c.mu.Lock()
	defer c.mu.Unlock()
	for n, i := range some {
		out[n] = "/" + c.entries[i].Path
	}
	return out
}

// readable says for the files at these places on both sides why they cannot be read, if so.
func (c *Comparison) readable(ctx context.Context, views [2]view, some []int) (out [2][]error, err error) {
	paths := c.paths(some)
	var errs [2]error
	var both sync.WaitGroup
	for side := range views {
		both.Go(func() {
			out[side], errs[side] = views[side].readable(ctx, paths)
		})
	}
	both.Wait()
	for side := range views {
		if errs[side] != nil {
			return out, c.failure(side, errs[side])
		}
	}
	return out, nil
}

// judgeReadable settles files of the same size and time.
func (c *Comparison) judgeReadable(some []int, errs [2][]error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for n, i := range some {
		e := c.entries[i]
		c.counts[e.State]--
		e.Errs = [2]error{errs[treediff.Left][n], errs[treediff.Right][n]}
		e.State = treediff.Same
		if e.Errs != [2]error{} {
			e.State = treediff.Unread
		}
		c.entries[i] = e
		c.counts[e.State]++
	}
}

// sums are the checksums of the files at these places on both sides.
func (c *Comparison) sums(ctx context.Context, views [2]view, some []int) (sums [2][]checksum.Result, err error) {
	paths := c.paths(some)
	var errs [2]error
	var both sync.WaitGroup
	for side := range views {
		both.Go(func() {
			sums[side], errs[side] = checksum.Sum(ctx, &views[side], false, paths, &c.progress)
		})
	}
	both.Wait()
	for side := range views {
		if errs[side] != nil {
			return sums, c.failure(side, errs[side])
		}
		for _, r := range sums[side] {
			if errors.Is(r.Err, fsys.ErrDisconnected) {
				return sums, c.failure(side, r.Err)
			}
		}
	}
	return sums, nil
}

func (c *Comparison) judge(some []int, sums [2][]checksum.Result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for n, i := range some {
		e, left, right := c.entries[i], sums[treediff.Left][n], sums[treediff.Right][n]
		c.counts[e.State]--
		e.Errs = [2]error{left.Err, right.Err}
		e.Checked = left.Err == nil && right.Err == nil
		switch {
		case !e.Checked:
			e.State = treediff.Unread
		case left.Sum == right.Sum:
			e.State = treediff.Same
		default:
			e.State, e.Why = treediff.Different, treediff.ByContent
		}
		c.entries[i] = e
		c.counts[e.State]++
	}
}
