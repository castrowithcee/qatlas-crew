package server

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// decodeLayoutApply reads the arguments of layout.apply, which are refused as a
// whole if anything in them is unknown or out of bounds.
func decodeLayoutApply(raw json.RawMessage) (api.LayoutApply, error) {
	var p api.LayoutApply
	if len(raw) > api.MaxLayoutBytes {
		return p, invalid("the layout is longer than %d bytes", api.MaxLayoutBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, invalid("%s", truncate(err.Error(), maxErrorText))
	}
	targets := 0
	for _, given := range []bool{p.Space != "", p.Tab != "", p.NewSpace} {
		if given {
			targets++
		}
	}
	switch {
	case targets != 1:
		return p, invalid("give one of space, tab and new_space")
	case p.Tab != "" && p.Layout.Format == api.LayoutFormatPanes && len(p.Layout.Tabs) != 1:
		return p, invalid("only a layout of one tab can replace a tab")
	}
	return p, checkLayout(p.Layout)
}

// checkLayout is used for layouts that are applied and for those exported, so
// that none is handed out that would be refused.
func checkLayout(l api.Layout) error {
	if err := checkName(l.Name); err != nil {
		return err
	}
	switch l.Format {
	case api.LayoutFormat:
		return checkLayoutStacks(l)
	case api.LayoutFormatPanes:
		return checkLayoutTabs(l)
	}
	return invalid("unknown layout format %d", l.Format)
}

func checkLayoutStacks(l api.Layout) error {
	if l.Root == nil || len(l.Tabs) > 0 {
		return invalid("a layout of format %d has root and no tabs beside it", l.Format)
	}
	stacks, tabs := 0, 0
	if err := checkLayoutStack(l.Root, 1, &stacks, &tabs); err != nil {
		return err
	}
	if tabs > api.MaxLayoutPanes {
		return invalid("a layout has at most %d tabs", api.MaxLayoutPanes)
	}
	return nil
}

func checkLayoutStack(n *api.LayoutStack, depth int, stacks, tabs *int) error {
	if depth > api.MaxLayoutDepth {
		return invalid("the layout is deeper than %d", api.MaxLayoutDepth)
	}
	if n.Direction != "" {
		if len(n.Tabs) > 0 {
			return invalid("a split holds no tabs")
		}
		if err := checkLayoutSplit(n.Direction, n.Ratio, n.First != nil && n.Second != nil); err != nil {
			return err
		}
		if err := checkLayoutStack(n.First, depth+1, stacks, tabs); err != nil {
			return err
		}
		return checkLayoutStack(n.Second, depth+1, stacks, tabs)
	}
	switch *stacks++; {
	case *stacks > api.MaxLayoutStacks:
		return invalid("a layout has at most %d stacks", api.MaxLayoutStacks)
	case n.First != nil || n.Second != nil || n.Ratio != 0:
		return invalid("a stack has no ratio and no parts")
	case len(n.Tabs) == 0:
		return invalid("a stack has at least one tab")
	}
	*tabs += len(n.Tabs)
	for _, t := range n.Tabs {
		if err := checkLayoutTab(t); err != nil {
			return err
		}
	}
	return nil
}

func checkLayoutTab(t api.LayoutTerminal) error {
	switch {
	case t.Kind == state.KindTerminal:
	case !slices.Contains(api.Allowed(t, "kind"), string(t.Kind)):
		return invalid("unknown kind of tab %q", truncate(string(t.Kind), 16))
	case t.PaneName != "" || len(t.Command) > 0 || len(t.Env) > 0:
		return invalid("a tab with %s has no terminal", t.Kind)
	}
	if t.Kind == state.KindFile {
		if err := checkTabPath(t.Path); err != nil {
			return err
		}
	} else if t.Path != "" {
		return invalid("only a file has a path")
	}
	if err := checkName(t.Name); err != nil {
		return err
	}
	return checkLayoutPane(t.PaneName, api.Launch{Command: t.Command, Dir: t.Dir, Env: t.Env})
}

func checkLayoutSplit(direction string, ratio float64, whole bool) error {
	switch {
	case direction != api.Right && direction != api.Down:
		return invalid("a split goes right or down")
	case !whole:
		return invalid("a split needs first and second")
	case !(ratio > 0 && ratio < 1):
		return invalid("ratio %g is not between 0 and 1", ratio)
	}
	return nil
}

func checkLayoutTabs(l api.Layout) error {
	switch {
	case l.Root != nil:
		return invalid("a layout of format %d has tabs and no root", l.Format)
	case len(l.Tabs) == 0 || len(l.Tabs) > api.MaxLayoutTabs:
		return invalid("a layout has 1 to %d tabs", api.MaxLayoutTabs)
	}
	total := 0
	for i := range l.Tabs {
		if err := checkName(l.Tabs[i].Name); err != nil {
			return err
		}
		panes := 0
		if err := checkLayoutNode(&l.Tabs[i].Root, 1, &panes); err != nil {
			return err
		}
		total += panes
	}
	if total > api.MaxLayoutPanes {
		return invalid("a layout has at most %d panes", api.MaxLayoutPanes)
	}
	return nil
}

func checkLayoutNode(n *api.LayoutNode, depth int, panes *int) error {
	if depth > api.MaxLayoutDepth {
		return invalid("the layout is deeper than %d", api.MaxLayoutDepth)
	}
	if n.Direction == "" {
		if *panes++; *panes > api.MaxLayoutTabPanes {
			return invalid("a tab of a layout has at most %d panes", api.MaxLayoutTabPanes)
		}
		if n.First != nil || n.Second != nil || n.Ratio != 0 {
			return invalid("a pane has no ratio and no parts")
		}
		return checkLayoutPane(n.Name, api.Launch{Command: n.Command, Dir: n.Dir, Env: n.Env})
	}
	if n.Name != "" || n.Dir != "" || len(n.Command) > 0 || len(n.Env) > 0 {
		return invalid("a split holds nothing of a pane")
	}
	if err := checkLayoutSplit(n.Direction, n.Ratio, n.First != nil && n.Second != nil); err != nil {
		return err
	}
	if err := checkLayoutNode(n.First, depth+1, panes); err != nil {
		return err
	}
	return checkLayoutNode(n.Second, depth+1, panes)
}

func checkLayoutPane(name string, l api.Launch) error {
	if err := checkName(name); err != nil {
		return err
	}
	for _, list := range [][]string{l.Command, l.Env} {
		for _, text := range list {
			if len(text) > api.MaxLayoutText {
				return invalid("an argument or variable is longer than %d bytes", api.MaxLayoutText)
			}
		}
	}
	return checkLaunch(l)
}
