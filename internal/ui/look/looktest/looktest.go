// Package looktest checks every toolbar that the tests of a package draw.
package looktest

import (
	"flag"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Main runs the tests of m and fails if a toolbar drawn by them has an action without an icon, or two actions with
// the same one.
func Main(m *testing.M) {
	var lock sync.Mutex
	found, bars := map[string]bool{}, 0
	look.Observe = func(actions []look.Action) {
		lock.Lock()
		defer lock.Unlock()
		bars++
		seen := map[string]string{}
		for _, a := range actions {
			name := string(look.ActionIcon(a.Label))
			if name == "" && a.Label == "" {
				name = a.Icon
			}
			switch other, twice := seen[name]; {
			case name == "":
				found[fmt.Sprintf("action %q has no icon", a.Label)] = true
			case twice:
				found[fmt.Sprintf("%q and %q have the same icon in one bar", other, a.Label)] = true
			default:
				seen[name] = a.Label
			}
		}
	}
	code := m.Run()
	for problem := range found {
		fmt.Fprintln(os.Stderr, problem)
		code = 1
	}
	if bars == 0 && flag.Lookup("test.run").Value.String() == "" { // chosen tests may draw none
		fmt.Fprintln(os.Stderr, "no toolbar was drawn")
		code = 1
	}
	os.Exit(code)
}
