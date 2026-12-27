package server

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func leaf(name, dir string, command ...string) *api.LayoutNode {
	return &api.LayoutNode{Name: name, Dir: dir, Command: command}
}

func split(direction string, ratio float64, first, second *api.LayoutNode) *api.LayoutNode {
	return &api.LayoutNode{Direction: direction, Ratio: ratio, First: first, Second: second}
}

func stackOf(tabs ...api.LayoutTerminal) *api.LayoutStack { return &api.LayoutStack{Tabs: tabs} }

func beside(direction string, ratio float64, first, second *api.LayoutStack) *api.LayoutStack {
	return &api.LayoutStack{Direction: direction, Ratio: ratio, First: first, Second: second}
}

func (c *testClient) exported(id state.ID) (l api.Layout) {
	c.t.Helper()
	c.must(api.MethodLayoutExport, api.Target{ID: id}, &l)
	return l
}

func wantLayout(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(want)
		t.Errorf("layout\n%s\nwant\n%s", a, b)
	}
}

func TestLayoutRoundTrip(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	c := s.connect()
	dir := t.TempDir()
	want := api.Layout{Format: api.LayoutFormat, Name: "work", Root: beside(api.Right, 0.7,
		stackOf(api.LayoutTerminal{Name: "edit", PaneName: "editor", Dir: dir}, api.LayoutTerminal{Name: "2", Dir: dir}),
		beside(api.Down, 0.3, stackOf(api.LayoutTerminal{Dir: dir, Command: []string{"make", "watch"}}),
			stackOf(api.LayoutTerminal{Name: "log", Dir: dir})))}
	var made api.LayoutApplied
	c.must(api.MethodLayoutApply, api.LayoutApply{NewSpace: true, Layout: want}, &made)
	if len(made.Tabs) != 4 || len(made.Panes) != 4 {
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
	wantLayout(t, c.exported(made.Space), want)
	wantLayout(t, c.exported(made.Tabs[2]).Root, want.Root.Second.First)

	// It can take the place of a tab, which is then gone.
	var replaced api.LayoutApplied
	two := api.Layout{Format: api.LayoutFormat, Root: beside(api.Down, 0.5,
		stackOf(api.LayoutTerminal{PaneName: "new", Dir: dir}, api.LayoutTerminal{Name: "more", Dir: dir}),
		stackOf(api.LayoutTerminal{Name: "low", Dir: dir}))}
	c.must(api.MethodLayoutApply, api.LayoutApply{Tab: made.Tabs[0], Layout: two}, &replaced)
	want.Root.First = beside(api.Down, 0.5, stackOf(api.LayoutTerminal{Name: "edit", PaneName: "new", Dir: dir},
		two.Root.First.Tabs[1], want.Root.First.Tabs[1]), two.Root.Second)
	wantLayout(t, c.exported(made.Space), want)
}

func TestLayoutJoinsTheActiveStack(t *testing.T) {
	_, c, made, _ := script(t)
	var out api.LayoutApplied
	c.must(api.MethodLayoutApply, api.LayoutApply{Space: made.Space, Layout: api.Layout{Format: api.LayoutFormat,
		Root: beside(api.Right, 0.6, stackOf(api.LayoutTerminal{Name: "a"}), stackOf(api.LayoutTerminal{Name: "b"}))}}, &out)
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	tabs := st.Spaces[0].Tabs
	if len(tabs) != 3 || tabs[1].ID != out.Tabs[0] || tabs[1].Stack != tabs[0].Stack || tabs[2].Stack == tabs[0].Stack {
		t.Errorf("tabs %s", encode(tabs))
	}
}

// Every pane of format 1 becomes a tab. Those at the same place of several tabs share a stack.
func TestLayoutOfFormat1(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	c := s.connect()
	dir := t.TempDir()
	old := api.Layout{Format: api.LayoutFormatPanes, Name: "work", Tabs: []api.LayoutTab{
		{Name: "plain", Root: *leaf("", dir)},
		{Name: "edit", Root: *split(api.Right, 0.7,
			leaf("editor", dir),
			split(api.Down, 0.3, leaf("", dir, "make", "watch"), leaf("log", dir)))},
		{Root: *split(api.Right, 0.5, leaf("left", dir), leaf("right", dir))},
	}}
	var made api.LayoutApplied
	c.must(api.MethodLayoutApply, api.LayoutApply{NewSpace: true, Layout: old}, &made)
	wantLayout(t, c.exported(made.Space), api.Layout{Format: api.LayoutFormat, Name: "work", Root: beside(api.Right, 0.7,
		stackOf(api.LayoutTerminal{Name: "plain", Dir: dir}, api.LayoutTerminal{Name: "edit", PaneName: "editor", Dir: dir},
			api.LayoutTerminal{PaneName: "left", Dir: dir}),
		beside(api.Down, 0.3, stackOf(api.LayoutTerminal{Dir: dir, Command: []string{"make", "watch"}},
			api.LayoutTerminal{Name: "right", PaneName: "right", Dir: dir}),
			stackOf(api.LayoutTerminal{Name: "log", PaneName: "log", Dir: dir})))})
	// The panes are named in the order of the layout, whatever stack they are in.
	var names []string
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	for i, id := range made.Panes {
		for _, tab := range st.Spaces[0].Tabs {
			if p := tab.Pane(id); p != nil && tab.ID == made.Tabs[i] {
				names = append(names, p.Name)
			}
		}
	}
	if !reflect.DeepEqual(names, []string{"", "editor", "", "log", "left", "right"}) {
		t.Errorf("panes %q", names)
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
	layout := func(tabs []api.LayoutTab) api.Layout { return api.Layout{Format: api.LayoutFormatPanes, Tabs: tabs} }
	encoded := func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	}
	into := func(l api.Layout) string { return encoded(api.LayoutApply{Space: made.Space, Layout: l}) }
	for name, params := range map[string]string{
		"format":        into(api.Layout{Format: 3, Tabs: good}),
		"no tabs":       into(layout(nil)),
		"many tabs":     into(layout(make([]api.LayoutTab, api.MaxLayoutTabs+1))),
		"too deep":      into(layout(tab(deep))),
		"many panes":    into(layout(tab(wide))),
		"ratio":         into(layout(tab(split(api.Right, 1, leaf("", ""), leaf("", ""))))),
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

func TestLayoutChecksStacks(t *testing.T) {
	one := stackOf(api.LayoutTerminal{})
	tabs := []api.LayoutTab{{Root: *leaf("", "")}}
	deeper, wider := one, one
	for range api.MaxLayoutDepth {
		deeper = beside(api.Right, 0.5, one, deeper)
	}
	for range 5 {
		wider = beside(api.Right, 0.5, wider, wider)
	}
	stacks := func(root *api.LayoutStack) api.Layout { return api.Layout{Format: api.LayoutFormat, Root: root} }
	for name, l := range map[string]api.Layout{
		"tabs in 2":     {Format: 2, Tabs: tabs, Root: one},
		"root in 1":     {Format: 1, Tabs: tabs, Root: one},
		"no root":       stacks(nil),
		"empty stack":   stacks(stackOf()),
		"tabs of split": stacks(&api.LayoutStack{Direction: api.Right, Ratio: 0.5, First: one, Second: one, Tabs: one.Tabs}),
		"part":          stacks(&api.LayoutStack{First: one, Tabs: one.Tabs}),
		"deep stacks":   stacks(deeper),
		"many stacks":   stacks(wider),
		"all tabs":      stacks(stackOf(make([]api.LayoutTerminal, api.MaxLayoutPanes+1)...)),
		"stack ratio":   stacks(beside(api.Right, 0, one, one)),
		"half stack":    stacks(beside(api.Right, 0.5, one, nil)),
		"stack dir":     stacks(stackOf(api.LayoutTerminal{Dir: "here"})),
	} {
		if checkLayout(l) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := checkLayout(stacks(beside(api.Down, 0.5, one, stackOf(make([]api.LayoutTerminal, api.MaxLayoutPanes-1)...)))); err != nil {
		t.Error(err)
	}
}
