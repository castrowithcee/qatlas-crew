package server

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/codelimits"
	"github.com/castrowithcee/qatlas-kit/codemetrics"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// largeList is the answer for a measured repository: what is over its limits, or with all every file or function.
func largeList(result codemetrics.Result, limits codelimits.Limits, all string) api.OverviewLarge {
	var out api.OverviewLarge
	var over, entries []api.OverviewLargeEntry
	for _, f := range result.Files {
		functions := largeFunctions(f.Funcs)
		out.AllFiles++
		out.AllFunctions += len(functions)
		found := map[string]codelimits.Entry{}
		for _, e := range limits.Evaluate(f.File) {
			found[e.Function] = e
			if e.Function == "" {
				out.Files++
			} else {
				out.Functions++
			}
			entry := largeEntry(f, limits, e, functions[e.Function])
			over = append(over, entry)
		}
		switch all {
		case api.LargeAllFiles:
			e, ok := found[""]
			if !ok {
				e = codelimits.Entry{Target: codelimits.Target{Path: f.Path}, Lines: f.Lines, Chars: f.Chars}
			}
			entries = append(entries, largeEntry(f, limits, e, codemetrics.Func{}))
		case api.LargeAllFunctions:
			for name, fn := range functions {
				e, ok := found[name]
				if !ok {
					e = codelimits.Entry{Target: codelimits.Target{Path: f.Path, Function: name},
						Lines: fn.Lines(), Complexity: fn.Complexity}
				}
				entries = append(entries, largeEntry(f, limits, e, fn))
			}
		}
	}
	sortLarge(over)
	// The revision is that of what is over, whatever was asked for.
	out.Revision = revision([]any{out.Files, out.Functions, over})
	if all == "" {
		entries = over
	}
	sortLarge(entries)
	out.Entries = fitting(entries)
	out.Truncated = len(out.Entries) < len(entries)
	return out
}

func sortLarge(entries []api.OverviewLargeEntry) {
	slices.SortFunc(entries, func(a, b api.OverviewLargeEntry) int {
		return cmp.Or(cmp.Compare(b.Lines, a.Lines), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Function, b.Function))
	})
}

// largeFunctions are the functions of a file by name, as the limits count them: the longest of a name with the largest
// complexity. One without a name is left out.
func largeFunctions(funcs []codemetrics.Func) map[string]codemetrics.Func {
	out := map[string]codemetrics.Func{}
	for _, fn := range funcs {
		if fn.Name == "" {
			continue
		}
		old, ok := out[fn.Name]
		if ok {
			complexity := max(old.Complexity, fn.Complexity)
			if old.Lines() >= fn.Lines() {
				fn = old
			}
			fn.Complexity = complexity
		}
		out[fn.Name] = fn
	}
	return out
}

func largeEntry(f codemetrics.FileResult, limits codelimits.Limits, e codelimits.Entry, fn codemetrics.Func) api.OverviewLargeEntry {
	out := api.OverviewLargeEntry{Path: e.Path, Function: e.Function, Lines: e.Lines}
	if e.Function == "" {
		out.Chars, out.Tokens, out.Changes = e.Chars, f.EstimatedTokens(), f.Changes
		out.MaxLines, out.MaxChars = fileLimits(f.File, limits)
	} else {
		out.Line, out.Complexity = fn.Start, e.Complexity
		target := codelimits.Target{Path: e.Path, Function: e.Function}
		lines, _ := limits.TargetLimit(target, codelimits.FuncLines)
		complexity, _ := limits.TargetLimit(target, codelimits.FuncComplexity)
		out.MaxLines, out.MaxComplexity = max(int(lines), 0), max(int(complexity), 0)
	}
	for _, o := range e.Over {
		out.Over = append(out.Over, api.OverviewLargeExcess{Rule: string(o.Rule), Value: o.Value, Limit: int(o.Limit)})
	}
	out.Text = largeText(e)
	return out
}

// largeText is the line for copying. For an entry within its limits the kit names none and leaves the word for them.
func largeText(e codelimits.Entry) string {
	return strings.TrimSuffix(strings.TrimSuffix(codelimits.Text([]codelimits.Entry{e}), "\n"), " (limits )")
}

// fileLimits are the limits of lines and characters of a file, zero for none. The kit knows which rules apply to which
// file, so it is asked about one of the same kind that passes every limit.
func fileLimits(f codemetrics.File, limits codelimits.Limits) (lines, chars int) {
	probe := codemetrics.File{Path: f.Path, Language: f.Language, Test: f.Test, Lines: math.MaxInt, Chars: math.MaxInt}
	for _, e := range limits.Evaluate(probe) {
		for _, o := range e.Over {
			switch o.Rule {
			case codelimits.LinesCode, codelimits.LinesTest, codelimits.LinesMarkdown, codelimits.LinesOther:
				lines = int(o.Limit)
			case codelimits.CharsCode, codelimits.CharsTest, codelimits.CharsMarkdown, codelimits.CharsOther:
				chars = int(o.Limit)
			}
		}
	}
	return lines, chars
}
