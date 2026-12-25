package overview

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

var _ ui.ActionLister = (*Area)(nil)

func (f *fixture) named() (actions, entries []string) {
	f.t.Helper()
	known := func(label string) {
		if name, _, _ := strings.Cut(label, ":"); about[name] == "" && !strings.Contains(label, "path") {
			f.t.Errorf("nothing says what %q does", label)
		}
	}
	for _, a := range f.area.Actions() {
		known(a.Label)
		actions = append(actions, a.Label)
		if a.Key == "" || a.Desc == "" {
			f.t.Errorf("%+v is not whole", a)
		}
	}
	for _, e := range f.area.MenuEntries() {
		known(e.Label)
		entries = append(entries, e.Label)
		if e.Msg == nil || e.Desc == "" {
			f.t.Errorf("%+v is not whole", e)
		}
	}
	return actions, entries
}

func TestActionsAndTyping(t *testing.T) {
	f := start(t, 100, 44, demo())
	f.open()
	f.wait("the repositories", func() bool { return f.shows("demo 3") })
	actions, entries := f.named()
	if !slices.Contains(actions, "Filter") || slices.Contains(actions, "Menu") || f.area.Typing() {
		t.Errorf("list: typing %t, %q", f.area.Typing(), actions)
	}
	for _, want := range []string{"Details", "Open as space", "Copy path"} {
		if !slices.Contains(entries, want) {
			t.Errorf("no %q in %q", want, entries)
		}
	}

	f.key("/")
	if actions, entries = f.named(); !f.area.Typing() || entries != nil || !slices.Contains(actions, "Done") {
		t.Errorf("filter: typing %t, %q, %q", f.area.Typing(), actions, entries)
	}
	f.key("esc")

	f.key("down")
	f.key("enter")
	if actions, entries = f.named(); f.area.Typing() || !slices.Contains(actions, "Git") || !slices.Contains(entries, "Copy path") {
		t.Errorf("page: typing %t, %q, %q", f.area.Typing(), actions, entries)
	}
}
