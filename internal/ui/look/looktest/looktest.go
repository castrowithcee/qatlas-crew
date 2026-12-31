// Package looktest checks the toolbars and buttons that the tests of a package draw.
package looktest

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// iconCode is an icon that was masked, as Go writes its placeholder or the character of a Nerd Font, or a placeholder
// that was not replaced.
var iconCode = regexp.MustCompile(`\\U00(03|0f|10)[0-9a-f]{4}|\\u[ef][0-9a-f]{3}|[\x{3E000}-\x{3EFFF}\x{10E000}-\x{10EFFF}]`)

// The second does what the first beside it does, with more files, and so shares its icon.
const stash, withNewFiles = "Stash changes", "With new files"

// Main runs the tests of m and fails if a toolbar drawn by them has an action without an icon, or two actions with
// the same one except these two, a window has a button without a tooltip, or a screen shows the code of an icon.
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
			case twice && !(other == stash && a.Label == withNewFiles):
				found[fmt.Sprintf("%q and %q have the same icon in one bar", other, a.Label)] = true
			default:
				seen[name] = a.Label
			}
		}
	}
	look.Untold = func(label string) {
		lock.Lock()
		defer lock.Unlock()
		if label == "Go" { // only tests ask with it
			return
		}
		found[fmt.Sprintf("button %q of a window has no tooltip: add it to buttonTips", label)] = true
	}
	look.Shown = func(screen string) {
		if !iconCode.MatchString(screen) {
			return
		}
		lock.Lock()
		defer lock.Unlock()
		for line := range strings.Lines(screen) {
			if !iconCode.MatchString(line) {
				continue
			}
			found[fmt.Sprintf("a screen shows the code of an icon: %+q", strings.TrimSpace(ansi.Strip(line)))] = true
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

// Untipped lists the buttons among targets, those of look, that tip leaves without a tooltip. Other targets are
// rows and text.
func Untipped(targets []tui.Target, tip func(x, y int) (tui.Target, string, bool)) (out []string) {
	for _, t := range targets {
		hit := tui.MouseResult{Item: t.Item}
		id, ok := look.ActionClicked(hit)
		if !ok {
			id, ok = look.Clicked(hit)
		}
		if !ok || t.Rect.Width == 0 {
			continue
		}
		if at, name, _ := tip(t.Rect.X, t.Rect.Y); at.Tip == "" || name == "" {
			out = append(out, fmt.Sprintf("button %q at %d,%d has no tooltip or no name: give its action a description",
				strings.TrimSpace(id), t.Rect.X, t.Rect.Y))
		}
	}
	return out
}
