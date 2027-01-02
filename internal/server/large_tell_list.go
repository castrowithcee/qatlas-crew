package server

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/codelimits"
	"github.com/castrowithcee/qatlas-kit/codemetrics"
)

const (
	// maxTold is how many files and functions one message names.
	maxTold = 20
	// maxToldLine is how many characters one of them takes at most. Its name is anything but trusted.
	maxToldLine = 300

	tellStart = "While you worked, these files or functions grew over their size limit. Please check whether splitting them makes sense."
	// The end is plain text: after a path like "@name" the agent would still offer something to choose.
	tellEnd = "Leave them as they are where splitting would not make the code better."
)

// largeSize names a value of a file or function.
type largeSize struct {
	codelimits.Target
	Rule codelimits.Rule
}

// everySize has each value of a file over its limit.
var everySize = func() codelimits.Limits {
	all := codelimits.Settings{Limits: map[codelimits.Rule]codelimits.Limit{}, Skip: []string{}}
	for _, r := range codelimits.Rules() {
		all.Limits[r] = 0
	}
	return codelimits.Config{Settings: all}.For("")
}()

func addSizes(to map[largeSize]int, f codemetrics.File) {
	for _, e := range everySize.Evaluate(f) {
		for _, o := range e.Over {
			to[largeSize{e.Target, o.Rule}] = o.Value
		}
	}
}

// grown is what is over its limits now and larger than before, each with the rules for which that holds.
func grown(before, now codemetrics.Result, limits codelimits.Limits) (out []codelimits.Entry) {
	files, unknown := map[string]codemetrics.File{}, map[string]bool{}
	for _, f := range before.Files {
		files[f.Path] = f.File
	}
	for _, s := range before.Skipped {
		unknown[s.Path] = true
	}
	var left map[largeSize]int
	for _, f := range now.Files {
		over := limits.Evaluate(f.File)
		if len(over) == 0 || unknown[f.Path] {
			continue
		}
		was := map[largeSize]int{}
		if old, ok := files[f.Path]; ok {
			addSizes(was, old)
		}
		for _, e := range over {
			e.Over = slices.DeleteFunc(e.Over, func(o codelimits.Excess) bool {
				size, known := was[largeSize{e.Target, o.Rule}]
				if !known {
					if left == nil {
						left = goneSizes(before, now)
					}
					size = left[moved(e.Target, o.Rule)]
				}
				return o.Value <= size
			})
			if len(e.Over) > 0 {
				out = append(out, e)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b codelimits.Entry) int { return b.Lines - a.Lines })
	return out
}

// moved names a value without its folder, or that of a function without its file.
func moved(t codelimits.Target, r codelimits.Rule) largeSize {
	if t.Function != "" {
		return largeSize{codelimits.Target{Function: t.Function}, r}
	}
	return largeSize{codelimits.Target{Path: path.Base(t.Path)}, r}
}

// goneSizes are the largest values of what is gone from its place: a file or function that only moved has not grown.
func goneSizes(before, now codemetrics.Result) map[largeSize]int {
	were, are, out := map[largeSize]int{}, map[largeSize]int{}, map[largeSize]int{}
	for _, f := range before.Files {
		addSizes(were, f.File)
	}
	for _, f := range now.Files {
		addSizes(are, f.File)
	}
	for size, value := range were {
		if _, ok := are[size]; !ok {
			key := moved(size.Target, size.Rule)
			out[key] = max(out[key], value)
		}
	}
	return out
}

// tellText is the message about entries and those of them that it names.
func tellText(entries []codelimits.Entry) (string, []codelimits.Entry) {
	named := entries[:min(len(entries), maxTold)]
	lines := []string{tellStart}
	for _, e := range named {
		line := []rune(largeText(e))
		if len(line) > maxToldLine {
			line = append(line[:maxToldLine-1], '…')
		}
		lines = append(lines, string(line))
	}
	if more := len(entries) - len(named); more > 0 {
		lines = append(lines, "and "+strconv.Itoa(more)+" more")
	}
	return strings.Join(append(lines, tellEnd), "\n"), named
}
