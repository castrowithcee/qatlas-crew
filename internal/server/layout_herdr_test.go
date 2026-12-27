// The test cases in this file are adapted from herdr (src/app/api/layouts.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestLayoutApplyReplacesTabWithRequestedTree(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	c, _ := s.attach(120, 40)
	var made api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{}, &made)
	starter.next(t)

	var out api.LayoutApplied
	c.must(api.MethodLayoutApply, api.LayoutApply{Tab: made.Tab, Focus: true, Layout: api.Layout{
		Format: api.LayoutFormatPanes,
		Tabs: []api.LayoutTab{{Name: "dev", Root: *split(api.Right, 0.7,
			leaf("editor", ""), leaf("tests", "", "go", "test"))}},
	}}, &out)
	starter.next(t)
	starter.next(t)

	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	tabs := st.Spaces[0].Tabs
	if len(tabs) != 2 || tabs[0].Name != "dev" || tabs[0].ID != out.Tabs[0] {
		t.Fatalf("tabs = %+v", tabs)
	}
	var got api.Layout
	c.must(api.MethodLayoutExport, api.Target{ID: out.Space}, &got)
	root := got.Root
	if root.Direction != api.Right || root.Ratio != 0.7 || root.First.Tabs[0].PaneName != "editor" ||
		root.Second.Tabs[0].PaneName != "tests" || len(root.Second.Tabs[0].Command) != 2 {
		t.Errorf("layout = %+v", root)
	}
}

func TestLayoutApplyNewTabFollowsFocusedPaneDirectory(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	c, _ := s.attach(120, 40)
	dir := t.TempDir()
	var made api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{Launch: api.Launch{Dir: dir}, Focus: true}, &made)
	starter.next(t)

	c.must(api.MethodLayoutApply, api.LayoutApply{Space: made.Space, Layout: api.Layout{
		Format: api.LayoutFormatPanes, Tabs: []api.LayoutTab{{Name: "cached", Root: *leaf("", "")}},
	}}, nil)
	if got := starter.next(t).opts.Dir; got != dir {
		t.Errorf("directory = %q, want %q", got, dir)
	}
}
