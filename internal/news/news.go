// Package news reads what is new in each release of qcrew.
package news

import (
	_ "embed"
	"slices"
	"strconv"
	"strings"
)

// Text is the news file of this program.
//
//go:embed news.md
var Text string

// ReleasesURL is the page with everything that has changed.
const ReleasesURL = "https://github.com/castrowithcee/qatlas-crew/releases"

// Release is what is new in one version.
type Release struct {
	Version string   // a tag such as v1.2.3
	Lines   []string // as in the file, without blank lines at the ends
}

// Parse returns the releases of text in its order. What comes before the first of them is not part of one.
func Parse(text string) []Release {
	var out []Release
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if version, ok := strings.CutPrefix(line, "## "); ok {
			out = append(out, Release{Version: strings.TrimSpace(version)})
		} else if n := len(out); n > 0 && (line != "" || len(out[n-1].Lines) > 0) {
			out[n-1].Lines = append(out[n-1].Lines, line)
		}
	}
	for i := range out {
		for n := len(out[i].Lines); n > 0 && out[i].Lines[n-1] == ""; n-- {
			out[i].Lines = out[i].Lines[:n-1]
		}
	}
	return out
}

// Between returns what somebody who has had after and now has upto has not seen: the release upto and the final
// releases in between, newest first. Without after it is upto alone. It is empty if upto is not newer than after.
func Between(releases []Release, after, upto string) []Release {
	from, hasFrom := parse(after)
	to, ok := parse(upto)
	if !ok || after == upto || hasFrom && slices.Compare(from, to) > 0 {
		return nil
	}
	var out []Release
	for _, r := range releases {
		v, ok := parse(r.Version)
		between := ok && hasFrom && v[3] == 1 && slices.Compare(from, v) < 0 && slices.Compare(v, to) < 0
		if r.Version == upto || between {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b Release) int {
		x, _ := parse(a.Version)
		y, _ := parse(b.Version)
		return slices.Compare(y, x)
	})
	return out
}

// parse returns the numbers of a version tag and then 1, or 0 for a pre-release, which comes before the release.
func parse(version string) ([]int, bool) {
	rest, ok := strings.CutPrefix(version, "v")
	core, _, pre := strings.Cut(rest, "-")
	parts := strings.Split(core, ".")
	if !ok || len(parts) != 3 {
		return nil, false
	}
	out := make([]int, 0, 4)
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	if pre {
		return append(out, 0), true
	}
	return append(out, 1), true
}
