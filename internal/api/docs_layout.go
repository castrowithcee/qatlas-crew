package api

import "maps"

func init() { maps.Copy(fieldDocs, layoutDocs) }

var layoutDocs = map[string]string{
	"api.Layout.format":            "number of the format: 2, or 1 with tabs that are split into panes, which is only read",
	"api.Layout.name":              "name of the space, used for a new one",
	"api.Layout.root":              "the stacks with their tabs, in format 2",
	"api.Layout.tabs":              "the tabs in their order, only in format 1",
	"api.LayoutStack.direction":    "right or down for a split, missing for a stack",
	"api.LayoutStack.ratio":        "share of the first part of a split, between 0 and 1",
	"api.LayoutStack.first":        "left or upper part of a split",
	"api.LayoutStack.second":       "right or lower part",
	"api.LayoutStack.tabs":         "the tabs of a stack in their order",
	"api.LayoutTerminal.name":      "name of the tab",
	"api.LayoutTerminal.pane_name": "name of its pane",
	"api.LayoutTerminal.dir":       "absolute directory of the pane on the server's machine",
	"api.LayoutTerminal.command":   "program of the pane with its arguments, the default shell if missing",
	"api.LayoutTerminal.env":       "KEY=value variables on top of the default environment",

	"api.LayoutTab.name":       "name of the tab, which goes to its first pane",
	"api.LayoutTab.root":       "the panes of the tab, each becomes a tab in a stack",
	"api.LayoutNode.direction": "right or down for a split, missing for a pane",
	"api.LayoutNode.ratio":     "share of the first part of a split, between 0 and 1",
	"api.LayoutNode.first":     "left or upper part of a split",
	"api.LayoutNode.second":    "right or lower part",
	"api.LayoutNode.name":      "name of the pane",
	"api.LayoutNode.dir":       "absolute directory of the pane on the server's machine",
	"api.LayoutNode.command":   "program of the pane with its arguments, the default shell if missing",
	"api.LayoutNode.env":       "KEY=value variables on top of the default environment",

	"api.LayoutApply.space":     "add the tabs to this space, those of the first stack to its active one",
	"api.LayoutApply.tab":       "replace this tab and end its program",
	"api.LayoutApply.new_space": "create a space for the layout",
	"api.LayoutApply.focus":     "show the first new tab",
	"api.LayoutApply.layout":    "the layout to build",

	"api.LayoutApplied.space": "space of the new tabs",
	"api.LayoutApplied.tabs":  "the new tabs, or the one with files, git or an overview that was there",
	"api.LayoutApplied.panes": "their panes, in the same order, empty without a terminal",
}
