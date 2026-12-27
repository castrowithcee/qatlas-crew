package clienttest

import (
	"cmp"
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

var sides = map[string]state.Direction{
	api.Left: state.Left, api.Right: state.Right, api.Up: state.Up, api.Down: state.Down,
}

func (s *Server) border(method string, p params) error {
	if method == api.MethodPaneEven {
		return s.session.EvenRow(p.Pane, sides[p.Side])
	}
	return s.session.SetBorder(p.Pane, sides[p.Side], p.Ratio)
}

// newTab is tab.create without the focus. The caller holds mu.
func (s *Server) newTab(p params) (state.ID, error) {
	if p.Stack != "" {
		return s.session.NewTabIn(p.Stack, p.Name, p.Group)
	}
	return s.session.NewTab(p.Space, p.Name, p.Group)
}

// openTab is tab.open, which always shows the tab. A folder is "/work", that of the
// worktree group, or what the info of the pane says. The caller holds mu.
func (s *Server) openTab(p params) error {
	if p.Space == "" {
		p.Space = s.session.LastSpace(me)
	}
	sp, err := s.session.FindSpace(p.Space)
	if err != nil {
		return err
	}
	dir := cmp.Or(p.Dir, "/work")
	if _, g, err := s.session.FindPlace(p.Group); err == nil && g != nil && p.Dir == "" {
		dir = g.Path
	}
	path, _ := p.Path.(string)
	shows := state.Content{Kind: p.Kind, Dir: dir, Path: path}
	if p.Of != "" {
		if shows, err = s.contentOf(p); err != nil {
			return err
		}
	}
	if t := sp.ShowingSame(shows, p.Group); t != nil {
		return s.session.SelectTab(me, t.ID)
	}
	id, err := s.session.NewTabOf(shows, p.Space, p.Stack, p.Name, p.Group)
	if err != nil {
		return err
	}
	_, t, err := s.session.FindTab(id)
	switch {
	case err != nil:
	case p.Side != "":
		err = s.session.MoveTabBeside(id, t.Stack, sides[p.Side], p.Ratio)
	case p.Index != nil:
		err = s.session.MoveTabTo(id, t.Stack, *p.Index)
	}
	return errors.Join(err, s.session.SelectTab(me, id))
}

// contentOf is what tab.open shows of a pane, tab or space. The caller holds mu.
func (s *Server) contentOf(p params) (state.Content, error) {
	of, dir := p.Of, ""
	if _, t, err := s.session.FindTab(p.Of); err == nil {
		of, dir = t.Key(), t.Dir
		if t.Kind == state.KindMirror && p.Kind != state.KindMirror {
			of = t.Of
		}
	} else if _, err := s.session.FindSpace(p.Of); err == nil {
		of = s.session.LastPane(me, p.Of)
	}
	if p.Kind == state.KindMirror {
		return state.Content{Kind: p.Kind, Of: of}, nil
	}
	dir = cmp.Or(dir, s.describe(of).Dir, "/work")
	return state.Content{Kind: p.Kind, Dir: dir, Away: dir != "/work"}, nil
}

// stack answers the methods on stacks. The caller holds mu.
func (s *Server) stack(method string, p params) error {
	switch method {
	case api.MethodStackSplit:
		tab, err := s.session.SplitStack(p.Stack, sides[p.Direction], p.Ratio, p.Name, "")
		if err != nil {
			return err
		}
		_, t, err := s.session.FindTab(tab)
		if err != nil {
			return err
		}
		return s.session.FocusPane(me, t.Pane.ID)
	case api.MethodStackFocus:
		return s.session.SelectStack(me, p.ID)
	case api.MethodStackFocusLast:
		return s.session.SelectLastStack(me)
	case api.MethodStackSwap:
		return s.session.SwapStacks(p.Stack, p.With)
	case api.MethodStackZoom:
		return s.zoomStacks(p)
	case api.MethodStackMoveTab:
		return s.session.MoveTabTo(p.Tab, p.Stack, p.index())
	case api.MethodStackSplitTab:
		return s.session.MoveTabBeside(p.Tab, p.Stack, sides[p.Direction], p.Ratio)
	case api.MethodStackResize:
		return s.session.SetStackBorder(p.Stack, sides[p.Side], p.Ratio)
	case api.MethodStackEven:
		return s.session.EvenStacks(p.Stack, sides[p.Side])
	}
	return nil // stack.list changes nothing
}

func (s *Server) zoomStacks(p params) error {
	sp, err := s.session.FindSpace(p.Space)
	if err != nil {
		return err
	}
	return s.session.ZoomStacks(p.Space, p.Mode == api.ZoomOn || p.Mode != api.ZoomOff && !sp.Zoomed)
}

// view is that of the client, nil in the background. The caller holds mu.
func (s *Server) view() *api.View {
	v, err := s.session.View(me)
	if err != nil || s.background {
		return nil
	}
	shown, _ := s.session.ShownTabs(me)
	active, _ := s.session.ActiveTabs(me)
	out := &api.View{Client: v.ID, Space: v.Space, Stack: v.Stack, Tab: v.Tab, Pane: v.Pane, Shown: shown, Active: active}
	if v.Pane == "" {
		out.Terminal = s.session.LastPane(me, v.Space)
	}
	return out
}

// stacks answers stack.list for the space in view. The caller holds mu.
func (s *Server) stacks() api.Stacks {
	v, _ := s.session.View(me)
	out := api.Stacks{Space: v.Space, Stacks: []api.StackInfo{}}
	sp, err := s.session.FindSpace(v.Space)
	if err != nil {
		return out
	}
	for _, st := range sp.Stacks() {
		info := api.StackInfo{ID: st.ID, X: st.Rect.X, Y: st.Rect.Y, Cols: st.Rect.W, Rows: st.Rect.H,
			Active: v.Stack == st.ID, Tab: s.session.ActiveTab(me, st.ID), Tabs: []state.ID{}}
		for _, t := range sp.StackTabs(st.ID) {
			info.Tabs = append(info.Tabs, t.ID)
		}
		out.Stacks = append(out.Stacks, info)
	}
	return out
}
