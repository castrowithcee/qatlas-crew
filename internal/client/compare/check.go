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
// of the same size, also those that count as the same.
func (c *Comparison) check(ctx context.Context, views [2]view) error {
	all, _ := c.diff.Entries(math.MaxInt, treediff.Same, treediff.Maybe, treediff.Different, treediff.OnlyLeft,
		treediff.OnlyRight, treediff.Unread)
	var open []int
	c.mu.Lock()
	c.entries, c.counts, c.state = append([]treediff.Entry{}, all...), c.diff.Status().Counts, Checking
	for i, e := range c.entries {
		if e.State == treediff.Maybe {
			open = append(open, i)
			c.bytes += e.Sizes[treediff.Left] + e.Sizes[treediff.Right]
		}
	}
	c.mu.Unlock()
	ctx, end := fsys.AsOne(ctx)
	defer end()
	for some := range slices.Chunk(open, batch) {
		sums, err := c.sums(ctx, views, some)
		if err != nil {
			return err
		}
		c.judge(some, sums)
	}
	return nil
}

// sums are the checksums of the files at these places on both sides.
func (c *Comparison) sums(ctx context.Context, views [2]view, some []int) (sums [2][]checksum.Result, err error) {
	paths := make([]string, len(some))
	c.mu.Lock()
	for n, i := range some {
		paths[n] = "/" + c.entries[i].Path
	}
	c.mu.Unlock()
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
