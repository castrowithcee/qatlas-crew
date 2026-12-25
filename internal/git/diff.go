package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Diff is how the two sides of one file differ.
type Diff struct {
	// Binary says that git compares no lines, and Cut that the diff is too long and lacks its end.
	Binary, Cut bool
	// OldMode and NewMode are the modes of git, such as 100644, where they differ or a side is missing.
	OldMode, NewMode string
	Hunks            []Hunk
}

// Hunk is a part of a file with what changed there and some lines around it.
type Hunk struct {
	// OldStart and NewStart are the first lines of the two sides, counted from 1, and the others how many there are.
	OldStart, OldLines, NewStart, NewLines int
	// Section is the text git names the part by, such as the function around it.
	Section string
	Lines   []Line
}

// Line is a line of a Hunk.
type Line struct {
	// Sign is ' ' on both sides, '-' only in the old and '+' only in the new one.
	Sign byte
	// Text is the line without its line break.
	Text string
	// NoBreak says that the file ends here without a line break.
	NoBreak bool
}

// maxDiff is how many bytes of a diff are read.
const maxDiff = 4 << 20

// compareOptions keep a comparison from running a program, and its form independent of the configuration.
var compareOptions = []string{"--no-ext-diff", "--no-textconv", "--no-color", "--submodule=short", "--ignore-submodules=dirty", "--unified=3",
	"--inter-hunk-context=0", "--find-renames"}

// Compare returns what is staged of c, or else what the working tree changes beyond that. A file in conflict is
// compared with the own side. It changes nothing and runs nothing of the repository.
func Compare(ctx context.Context, root string, c Change, staged bool) (Diff, error) {
	settings, err := noFilters(ctx, root)
	if err != nil {
		return Diff{}, err
	}
	args := append([]string{"diff"}, compareOptions...)
	paths := []string{c.Path}
	switch {
	case c.Untracked:
		args, paths = append(args, "--no-index"), []string{os.DevNull, c.Path}
	case c.Unmerged:
		args = append(args, "--ours")
	case staged:
		args = append(args, "--cached")
	}
	if c.From != "" && (c.Index == Renamed || c.Index == Copied) == staged {
		paths = append(paths, c.From)
	}
	return compare(ctx, root, settings, append(append(args, "--"), paths...), c.Untracked)
}

// compare runs args, which compare one file. Only with differ does git end with 1 to say that two files differ.
func compare(ctx context.Context, root string, settings, args []string, differ bool) (Diff, error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	out := &limited{stop: stop}
	end, err := look(ctx, root, settings, out, args...)
	switch {
	case errors.Is(err, errFull):
	case err != nil:
		return Diff{}, err
	case end.code > 1 || end.code == 1 && !differ:
		return Diff{}, end.refusal()
	}
	d := parseDiff(out.buf.String())
	d.Cut = out.full
	return d, nil
}

var errFull = errors.New("the diff is too long")

// limited keeps the first maxDiff bytes and then ends the command.
type limited struct {
	buf  bytes.Buffer // not embedded: the promoted ReadFrom would bypass Write
	full bool
	stop context.CancelCauseFunc
}

func (l *limited) Write(p []byte) (int, error) {
	if l.buf.Len()+len(p) > maxDiff {
		l.full = true
		l.stop(errFull)
		return 0, errFull
	}
	return l.buf.Write(p)
}

// Reset drops what was read.
func (l *limited) Reset() {
	l.buf.Reset()
	l.full = false
}

var hunkHead = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@ ?(.*)$`)

// parseDiff reads the diff of one file.
func parseDiff(out string) Diff {
	var d Diff
	var h *Hunk
	old, now := 0, 0
	for text := range strings.Lines(out) {
		text = strings.TrimSuffix(text, "\n")
		// The numbers in the head of a hunk say where it ends, so no line of the file can pass for a head.
		if h != nil && strings.HasPrefix(text, `\`) {
			if n := len(h.Lines); n > 0 {
				h.Lines[n-1].NoBreak = true
			}
			continue
		}
		if h != nil && (old > 0 || now > 0) {
			if text == "" {
				text = " " // a setting lets git write an empty line so
			}
			h.Lines = append(h.Lines, Line{Sign: text[0], Text: text[1:]})
			if text[0] != '+' {
				old--
			}
			if text[0] != '-' {
				now--
			}
			continue
		}
		if m := hunkHead.FindStringSubmatch(text); m != nil {
			d.Hunks = append(d.Hunks, Hunk{OldStart: number(m[1]), OldLines: count(m[2]), NewStart: number(m[3]), NewLines: count(m[4]), Section: m[5]})
			h = &d.Hunks[len(d.Hunks)-1]
			old, now = h.OldLines, h.NewLines
			continue
		}
		h = nil
		d.head(text)
	}
	return d
}

func (d *Diff) head(text string) {
	for _, one := range []struct {
		prefix string
		into   *string
	}{{"old mode ", &d.OldMode}, {"deleted file mode ", &d.OldMode}, {"new mode ", &d.NewMode}, {"new file mode ", &d.NewMode}} {
		if mode, ok := strings.CutPrefix(text, one.prefix); ok {
			*one.into = mode
		}
	}
	d.Binary = d.Binary || strings.HasPrefix(text, "Binary files ")
}

func number(s string) int { n, _ := strconv.Atoi(s); return n }

// count is the number of lines in the head of a hunk, which git leaves out for one.
func count(s string) int {
	if s == "" {
		return 1
	}
	return number(s)
}
