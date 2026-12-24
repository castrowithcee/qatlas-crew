package server

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func leaf(name, dir string, command ...string) *api.LayoutNode {
	return &api.LayoutNode{Name: name, Dir: dir, Command: command}
}

func split(direction string, ratio float64, first, second *api.LayoutNode) *api.LayoutNode {
	return &api.LayoutNode{Direction: direction, Ratio: ratio, First: first, Second: second}
}

func TestLayoutRoundTrip(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	c := s.connect()
	dir := t.TempDir()
	want := api.Layout{Format: api.LayoutFormat, Name: "work", Tabs: []api.LayoutTab{
		{Name: "edit", Root: *split(api.Right, 0.7,
			leaf("editor", dir),
			split(api.Down, 0.3, leaf("", dir, "make", "watch"), leaf("log", dir)))},
		{Name: "2", Root: *leaf("", dir)},
	}}
	var made api.LayoutApplied
	c.must(api.MethodLayoutApply, api.LayoutApply{NewSpace: true, Layout: want}, &made)
	if len(made.Tabs) != 2 || len(made.Panes) != 4 {
		t.Fatalf("applied = %+v", made)
	}
	commands := 0
	for range made.Panes {
		term := starter.next(t)
		if len(term.opts.Command) > 0 {
			commands++
			if !reflect.DeepEqual(term.opts.Command, []string{"make", "watch"}) {
				t.Errorf("command = %q", term.opts.Command)
			}
		}
	}
	if commands != 1 {
		t.Errorf("%d panes started a command, want 1", commands)
	}
	var got api.Layout
	c.must(api.MethodLayoutExport, api.Target{ID: made.Space}, &got)
	if !reflect.DeepEqual(got, want) {
		a, _ := json.Marshal(got)
		t.Errorf("export = %s", a)
	}

	// One tab can take the place of another, which is then gone.
	var replaced api.LayoutApplied
	one := api.Layout{Format: api.LayoutFormat, Tabs: []api.LayoutTab{{Root: *leaf("new", "")}}}
	c.must(api.MethodLayoutApply, api.LayoutApply{Tab: made.Tabs[0], Layout: one}, &replaced)
	starter.next(t)
	var after api.Layout
	c.must(api.MethodLayoutExport, api.Target{ID: made.Space}, &after)
	if len(after.Tabs) != 2 || after.Tabs[0].Name != "edit" || after.Tabs[0].Root.Name != "new" {
		t.Errorf("after replace: %+v", after)
	}
}

func TestLayoutApplyRefuses(t *testing.T) {
	_, c, made, _ := script(t)
	var before api.Layout
	c.must(api.MethodLayoutExport, api.Target{ID: made.Space}, &before)

	deep := leaf("", "")
	for range api.MaxLayoutDepth {
		deep = split(api.Right, 0.5, leaf("", ""), deep)
	}
	wide := leaf("", "")
	for range 5 {
		wide = split(api.Right, 0.5, wide, wide)
	}
	tab := func(root *api.LayoutNode) []api.LayoutTab { return []api.LayoutTab{{Root: *root}} }
	good := tab(leaf("", ""))
	layout := func(tabs []api.LayoutTab) api.Layout { return api.Layout{Format: api.LayoutFormat, Tabs: tabs} }
	encoded := func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	}
	into := func(l api.Layout) string { return encoded(api.LayoutApply{Space: made.Space, Layout: l}) }
	for name, params := range map[string]string{
		"format":        into(api.Layout{Format: 2, Tabs: good}),
		"no tabs":       into(layout(nil)),
		"many tabs":     into(layout(make([]api.LayoutTab, api.MaxLayoutTabs+1))),
		"too deep":      into(layout(tab(deep))),
		"many panes":    into(layout(tab(wide))),
		"ratio":         into(layout(tab(split(api.Right, 0.95, leaf("", ""), leaf("", ""))))),
		"direction":     into(layout(tab(split(api.Left, 0.5, leaf("", ""), leaf("", ""))))),
		"half a split":  into(layout(tab(split(api.Right, 0.5, leaf("", ""), nil)))),
		"long name":     into(layout(tab(leaf(strings.Repeat("a", maxName+1), "")))),
		"long argument": into(layout(tab(leaf("", "", strings.Repeat("a", api.MaxLayoutText+1))))),
		"relative dir":  into(layout(tab(leaf("", "here")))),
		"later tab":     into(layout([]api.LayoutTab{good[0], {Root: *leaf("", "here")}})),
		"two targets":   encoded(api.LayoutApply{Space: made.Space, NewSpace: true, Layout: layout(good)}),
		"replace two":   encoded(api.LayoutApply{Tab: made.Tab, Layout: layout([]api.LayoutTab{good[0], good[0]})}),
		"no such space": encoded(api.LayoutApply{Space: "sp_999", Layout: layout(good)}),
		"unknown field": `{"new_space":true,"layout":{"format":1,"tabs":[{"root":{"shell":"x"}}]}}`,
		"size":          `{"new_space":true,` + strings.Repeat(" ", api.MaxLayoutBytes) + `"layout":{}}`,
	} {
		if err := c.call(api.MethodLayoutApply, json.RawMessage(params), nil); err == nil {
			t.Errorf("%s was applied", name)
		}
	}
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	var after api.Layout
	c.must(api.MethodLayoutExport, api.Target{ID: made.Space}, &after)
	if len(st.Spaces) != 1 || !reflect.DeepEqual(before, after) {
		t.Errorf("a refusal changed the session: %d spaces, %+v", len(st.Spaces), after)
	}
}
