//go:build !windows

package files

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fileops"
)

func TestPeopleComeBeforeTheSystem(t *testing.T) {
	all := []fileops.Account{{Name: "ada", ID: 1001}, {Name: "bin", ID: 2}, {Name: "nobody", ID: 65534}, {Name: "root", ID: 0}}
	if got := peopleFirst(all, 1000); !slices.Equal(got, []string{"root", "ada", "bin", "nobody"}) {
		t.Error(got)
	}
}
