package vt

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"
	"time"
)

// outputChunk is about 64 KiB of colored text, wide characters and links.
func outputChunk() []byte {
	var b bytes.Buffer
	for i := 0; b.Len() < 64<<10; i++ {
		fmt.Fprintf(&b, "\x1b[3%dm%06d\x1b[0m build step ⚡ 👨‍👩‍👧 ", i%8, i)
		if i%10 == 0 {
			fmt.Fprintf(&b, "\x1b]8;;https://example.com/%d\x1b\\link\x1b]8;;\x1b\\", i)
		}
		b.WriteString("lorem ipsum dolor sit amet\r\n")
	}
	return b.Bytes()
}

func TestThroughput100MB(t *testing.T) {
	const total = 100 << 20
	e := newEmulator(t, 120, 40)
	chunk := outputChunk()
	start := time.Now()
	written := 0
	for i := 0; written < total; i++ {
		e.Write(chunk)
		written += len(chunk)
		if i%100 == 0 {
			screen(t, e)
		}
	}
	elapsed := time.Since(start)
	t.Logf("%d MB in %s (%.0f MB/s)", written>>20, elapsed.Round(time.Millisecond),
		float64(written)/(1<<20)/elapsed.Seconds())
	if s := e.ScrollInfo(); s.MaxOffset == 0 {
		t.Errorf("no scrollback after %d bytes: %+v", written, s)
	}
}

// TestConcurrentUse runs every kind of call from several goroutines. Its
// value is in runs with the race detector.
func TestConcurrentUse(t *testing.T) {
	e := newEmulator(t, 80, 24)
	chunk := outputChunk()[:8<<10]
	calls := []func(i int){
		func(int) { e.Write(chunk) },
		func(int) { e.Write([]byte("\x1b]0;title\x07\x07\x1b]7;file:///tmp\x07\x1b[6n")) },
		func(int) { _, _ = e.Screen() },
		func(i int) { _, _ = e.Resize(uint16(60+i%40), uint16(10+i%20), 8, 16) },
		func(i int) { e.ScrollBy(-i % 7); _ = e.ScrollInfo() },
		func(i int) {
			_ = e.SetTheme(Theme{Foreground: &RGB{uint8(i), 0, 0}})
			e.SetColorScheme(ColorScheme(i % 3))
		},
	}
	var wg sync.WaitGroup
	for _, call := range calls {
		wg.Go(func() {
			for i := range 200 {
				call(i)
			}
		})
	}
	wg.Wait()
}

var fuzzFragments = []string{
	"text ", "⚡", "🇧🇷", "e\u0301", "\r\n", "\n", "\t", "\b", "\x07", "\x1b[", "\x1b]", "\x1bP", "\x1b\\",
	"\x1b[2J", "\x1b[H", "\x1b[999;999H", "\x1b[1;1H", "\x1b[K", "\x1b[L", "\x1b[M", "\x1b[3;7r", "\x1b[r",
	"\x1b[1m", "\x1b[0m", "\x1b[38;2;1;2;3m", "\x1b[48;5;200m", "\x1b[4:3m", "\x1b]8;;https://example.com\x1b\\",
	"\x1b]8;;\x1b\\", "\x1b]0;t\x07", "\x1b]52;c;aGk=\x07", "\x1b]7;file:///x\x07", "\x1b[?1049h", "\x1b[?1049l",
	"\x1b[?2026h", "\x1b[?2026l", "\x1b[?2027l", "\x1bc", "\x1b[6n", "\x1b[c", "\x1bP+q5463\x1b\\", "\x1b[14t",
	"\x1b]4;1;?\x07", "\x1b]11;?\x07", "\x1b[?996n", "\x1b[S", "\x1b[T", "\x1b[20@", "\x1b[5P", "\x1b#8",
}

// randomSequence joins random fragments and random bytes.
func randomSequence(r *rand.Rand) []byte {
	var b []byte
	for range r.IntN(200) {
		if r.IntN(8) == 0 {
			b = append(b, byte(r.IntN(256)))
			continue
		}
		b = append(b, fuzzFragments[r.IntN(len(fuzzFragments))]...)
	}
	return b
}

// FuzzWrite feeds arbitrary output and checks the emulator stays usable. A
// normal test run tries the seeds: fixed ones and random ones from a logged
// seed.
func FuzzWrite(f *testing.F) {
	seed := uint64(time.Now().UnixNano())
	f.Logf("random seed %d", seed)
	r := rand.New(rand.NewPCG(seed, 0))
	for _, s := range fuzzFragments {
		f.Add([]byte(s), uint8(10), uint8(5))
	}
	for range 200 {
		f.Add(randomSequence(r), uint8(r.IntN(200)), uint8(r.IntN(60)))
	}
	f.Fuzz(func(t *testing.T, data []byte, cols, rows uint8) {
		e := newEmulator(t, 20, 5)
		e.Write(data)
		mustResize(t, e, uint16(cols), uint16(rows), 8, 16)
		e.Write(data)
		e.ScrollBy(-3)
		s := screen(t, e)
		if s.Rows < MinRows || s.Cols < MinCols || len(s.Lines) != s.Rows {
			t.Fatalf("grid %dx%d with %d lines", s.Cols, s.Rows, len(s.Lines))
		}
	})
}
