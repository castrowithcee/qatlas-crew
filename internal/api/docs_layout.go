package api

import "maps"

func init() { maps.Copy(fieldDocs, layoutDocs) }

var layoutDocs = map[string]string{
	"api.Layout.format":        "number of the format, 1",
	"api.Layout.name":          "name of the space, used for a new one",
	"api.Layout.tabs":          "the tabs in their order",
	"api.LayoutTab.name":       "name of the tab",
	"api.LayoutTab.root":       "the split tree of the tab",
	"api.LayoutNode.direction": "right or down for a split, missing for a pane",
	"api.LayoutNode.ratio":     "share of the first part of a split, between 0 and 1",
	"api.LayoutNode.first":     "left or upper part of a split",
	"api.LayoutNode.second":    "right or lower part",
	"api.LayoutNode.name":      "name of the pane",
	"api.LayoutNode.dir":       "absolute directory of the pane on the server's machine",
	"api.LayoutNode.command":   "program of the pane with its arguments, the default shell if missing",
	"api.LayoutNode.env":       "KEY=value variables on top of the default environment",

	"api.LayoutApply.space":     "add the tabs to this space",
	"api.LayoutApply.tab":       "replace this tab and end its programs, the layout holds one tab",
	"api.LayoutApply.new_space": "create a space that holds the tabs",
	"api.LayoutApply.focus":     "show the first new tab",
	"api.LayoutApply.layout":    "the layout to build",

	"api.LayoutApplied.space": "space of the new tabs",
	"api.LayoutApplied.tabs":  "the new tabs",
	"api.LayoutApplied.panes": "the new panes",
}
