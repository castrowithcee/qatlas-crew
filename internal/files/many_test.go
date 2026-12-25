package files

import (
	"errors"
	"testing"
)

func TestReplaceBrokenOffKeepsBoth(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "d/in", "new")
	put(t, dir, "to/d/old", "old")
	broken := errors.New("broken off")
	setFault(t, func(string) error { return broken })
	out, err := tr.Move([]string{"d"}, "to", true)
	if err != nil || !errors.Is(out[0].Err, broken) || out[0].To != "" {
		t.Fatal(out, err)
	}
	if get(t, dir, "d/in") != "new" || get(t, dir, "to/d/old") != "old" || len(names(t, dir+"/to")) != 1 {
		t.Error("lost or left behind")
	}
}
