//go:build unix

package pty

import (
	"slices"
	"testing"
)

func TestLeaderFirst(t *testing.T) {
	for _, c := range []struct {
		name          string
		targets, want []int
	}{
		{"newest first", []int{30, 20, 10}, []int{10, 20, 30}},
		{"already first", []int{10, 20, 30}, []int{10, 20, 30}},
		{"leader gone", []int{30, 20}, []int{30, 20}},
		{"process groups", []int{-10, -20}, []int{-10, -20}},
		{"nothing left", nil, nil},
	} {
		if got := leaderFirst(slices.Clone(c.targets), 10); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
