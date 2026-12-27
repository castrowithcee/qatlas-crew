package server

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// layoutPlan is a layout of any format as it is built: a split, with direction,
// first and second, or a stack with its tabs.
type layoutPlan struct {
	direction     string
	ratio         float64
	first, second *layoutPlan
	tabs          []plannedTab
}

// plannedTab is a tab and its place among all of the layout.
type plannedTab struct {
	api.LayoutTerminal
	at int
}

func (p *layoutPlan) firstStack() *layoutPlan {
	for p.direction != "" {
		p = p.first
	}
	return p
}

// keep drops the tabs that fn does not want, and the stacks without any. It is nil if
// nothing is left.
func (p *layoutPlan) keep(fn func(plannedTab) bool) *layoutPlan {
	if p.direction == "" {
		if p.tabs = slices.DeleteFunc(p.tabs, func(t plannedTab) bool { return !fn(t) }); len(p.tabs) == 0 {
			return nil
		}
		return p
	}
	first, second := p.first.keep(fn), p.second.keep(fn)
	switch {
	case first == nil:
		return second
	case second == nil:
		return first
	}
	p.first, p.second = first, second
	return p
}

// planLayout expects a layout that checkLayout accepts and also returns the number
// of its tabs.
func planLayout(l api.Layout) (plan *layoutPlan, count int) {
	if l.Format == api.LayoutFormat {
		plan = planStacks(l.Root, &count)
		return plan, count
	}
	for i := range l.Tabs {
		next := planPanes(&l.Tabs[i].Root, &count)
		next.firstStack().tabs[0].Name = l.Tabs[i].Name
		if plan == nil {
			plan = next
		} else {
			plan.add(next)
		}
	}
	return plan, count
}

func planStacks(n *api.LayoutStack, count *int) *layoutPlan {
	if n.Direction != "" {
		first := planStacks(n.First, count)
		return &layoutPlan{direction: n.Direction, ratio: n.Ratio, first: first, second: planStacks(n.Second, count)}
	}
	out := &layoutPlan{}
	for _, t := range n.Tabs {
		out.tabs = append(out.tabs, plannedTab{t, *count})
		*count++
	}
	return out
}

// planPanes gives every pane of a tab of format 1 a stack. A pane that has a name
// gives it to its tab too.
func planPanes(n *api.LayoutNode, count *int) *layoutPlan {
	if n.Direction != "" {
		first := planPanes(n.First, count)
		return &layoutPlan{direction: n.Direction, ratio: n.Ratio, first: first, second: planPanes(n.Second, count)}
	}
	t := api.LayoutTerminal{Name: n.Name, PaneName: n.Name, Dir: n.Dir, Command: n.Command, Env: n.Env}
	*count++
	return &layoutPlan{tabs: []plannedTab{{t, *count - 1}}}
}

// add puts the panes of a further tab of format 1 into the stacks at the same
// places. A stack is only split where the tabs before were not.
func (p *layoutPlan) add(next *layoutPlan) {
	switch {
	case next.direction == "":
		to := p.firstStack()
		to.tabs = append(to.tabs, next.tabs...)
	case p.direction == "":
		here := p.tabs
		*p = *next
		to := p.firstStack()
		to.tabs = append(here, to.tabs...)
	default:
		p.first.add(next.first)
		p.second.add(next.second)
	}
}
