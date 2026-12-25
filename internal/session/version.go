package session

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// released are the tags of releases and their candidates. Everything else, such
// as "dev" or the invented version of a trial build, is not comparable.
var released = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-(alpha|beta|rc)\.(0|[1-9]\d*))?$`)

// Older reports whether version surely is an older release than than.
func Older(version, than string) bool {
	a, b := order(version), order(than)
	return a != nil && b != nil && slices.Compare(a, b) < 0
}

// order is a version as numbers that compare like it, nil if it is not comparable.
func order(version string) []int {
	parts := released.FindStringSubmatch(version)
	if parts == nil || strings.HasPrefix(version, "v0.0.0") {
		return nil
	}
	stage := map[string]int{"alpha": 0, "beta": 1, "rc": 2, "": 3}[parts[4]]
	if stage == 3 {
		parts[5] = "0"
	}
	out := []int{0, 0, 0, stage, 0}
	for i, text := range map[int]string{0: parts[1], 1: parts[2], 2: parts[3], 4: parts[5]} {
		n, err := strconv.Atoi(text)
		if err != nil {
			return nil
		}
		out[i] = n
	}
	return out
}
