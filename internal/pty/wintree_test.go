package pty

import (
	"maps"
	"slices"
	"testing"
)

func TestTrackDescendants(t *testing.T) {
	// pid → creation time of the processes running now.
	created := map[uint32]uint64{1: 10, 2: 20, 3: 30, 4: 40, 6: 5, 7: 50, 8: 60}
	parents := map[uint32]uint32{
		1: 0, // the program
		2: 1, // its child
		3: 2, // a grandchild
		4: 9, // a grandchild whose parent 9 has exited
		6: 1, // started before the program: an older process with a reused parent pid
		7: 0, // unrelated
		8: 7, // child of an unrelated process
	}
	known := map[uint32]uint64{1: 10, 9: 25}
	ct := func(pid uint32) uint64 { return created[pid] }
	live := trackDescendants(known, parents, ct)
	slices.Sort(live)
	if want := []uint32{1, 2, 3, 4}; !slices.Equal(live, want) {
		t.Fatalf("live = %v, want %v", live, want)
	}

	// The program, 6 and 2 exit; 2's pid goes to a new process 70 that
	// starts a child. 3 stays found, the new child of the reused pid does not.
	delete(parents, 1)
	delete(parents, 6)
	parents[2], created[2] = 0, 70
	parents[11], created[11] = 2, 80
	live = trackDescendants(known, parents, ct)
	slices.Sort(live)
	if want := []uint32{3, 4}; !slices.Equal(live, want) {
		t.Fatalf("after reuse: live = %v, want %v", live, want)
	}
	if _, ok := known[1]; ok {
		t.Error("an exited pid that no process names as parent was kept")
	}
	if _, ok := known[11]; ok {
		t.Error("the child of a reused pid was adopted")
	}

	// Unknown creation times never count.
	parents[12] = 3
	trackDescendants(known, parents, ct)
	if _, ok := known[12]; ok {
		t.Error("a process without creation time was adopted")
	}
}

// A pid that got a new owner after the table was read is not a descendant.
func TestForgetNewer(t *testing.T) {
	known := map[uint32]uint64{1: 60, 2: 20, 3: 50, 4: 51}
	forgetNewer(known, 1, 50)
	if want := (map[uint32]uint64{1: 60, 2: 20, 3: 50}); !maps.Equal(known, want) {
		t.Errorf("known = %v, want %v", known, want)
	}
}

func TestDescendants(t *testing.T) {
	parents := map[uint32]uint32{2: 1, 3: 2, 4: 1, 5: 3, 7: 6, 6: 7}
	for _, c := range []struct {
		root  uint32
		limit int
		want  []uint32
	}{
		{1, 64, []uint32{1, 2, 4, 3, 5}},
		{1, 2, []uint32{1, 2}},
		{3, 64, []uint32{3, 5}},
		{6, 64, []uint32{6, 7}}, // a loop left by reused pids
	} {
		if got := descendants(c.root, parents, c.limit); !slices.Equal(got, c.want) {
			t.Errorf("descendants(%d, %d) = %v, want %v", c.root, c.limit, got, c.want)
		}
	}
}
