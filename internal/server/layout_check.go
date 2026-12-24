package server

import (
	"bytes"
	"encoding/json"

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
	case p.Tab != "" && len(p.Layout.Tabs) != 1:
		return p, invalid("only a layout of one tab can replace a tab")
	}
	return p, checkLayout(p.Layout)
}

// checkLayout is used for layouts that are applied and for those exported, so
// that none is handed out that would be refused.
func checkLayout(l api.Layout) error {
	switch {
	case l.Format != api.LayoutFormat:
		return invalid("unknown layout format %d", l.Format)
	case len(l.Tabs) == 0 || len(l.Tabs) > api.MaxLayoutTabs:
		return invalid("a layout has 1 to %d tabs", api.MaxLayoutTabs)
	}
	if err := checkName(l.Name); err != nil {
		return err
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
		return checkLayoutPane(n)
	}
	switch {
	case n.Direction != api.Right && n.Direction != api.Down:
		return invalid("a split goes right or down")
	case n.First == nil || n.Second == nil:
		return invalid("a split needs first and second")
	case n.Name != "" || n.Dir != "" || len(n.Command) > 0 || len(n.Env) > 0:
		return invalid("a split holds nothing of a pane")
	case !(n.Ratio >= state.MinRatio && n.Ratio <= state.MaxRatio):
		return invalid("ratio %g is not between %g and %g", n.Ratio, state.MinRatio, state.MaxRatio)
	}
	if err := checkLayoutNode(n.First, depth+1, panes); err != nil {
		return err
	}
	return checkLayoutNode(n.Second, depth+1, panes)
}

func checkLayoutPane(n *api.LayoutNode) error {
	if n.First != nil || n.Second != nil || n.Ratio != 0 {
		return invalid("a pane has no ratio and no parts")
	}
	if err := checkName(n.Name); err != nil {
		return err
	}
	for _, list := range [][]string{n.Command, n.Env} {
		for _, text := range list {
			if len(text) > api.MaxLayoutText {
				return invalid("an argument or variable is longer than %d bytes", api.MaxLayoutText)
			}
		}
	}
	return checkLaunch(api.Launch{Command: n.Command, Dir: n.Dir, Env: n.Env})
}
