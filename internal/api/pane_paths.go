package api

import "maps"

// MethodPanePaths finds the files and folders that the screen of a pane names. It
// asks the system of the server whether they exist and opens none of them, and it
// asks for nothing that another machine would have to answer. It needs
// proto.CapPanePaths. The answer may take a moment, other requests go on
// meanwhile.
const MethodPanePaths = "pane.paths" // Target, PanePaths

// PanePaths are the paths on the screen of a pane as it was at Revision, that of
// the screen frames. A path is found relative to the folder the pane is in now.
type PanePaths struct {
	Revision uint64     `json:"revision"`
	Paths    []PanePath `json:"paths,omitempty"`
	// Partial says that some may be missing: the screen was just being drawn, the
	// file system is slow or there are too many.
	Partial bool `json:"partial,omitempty"`
}

// PanePath is a path that exists. The text comes from a program and must be
// treated as untrusted.
type PanePath struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`             // FileKindDir, else FileKindFile
	Line   int    `json:"line,omitempty"`   // from 1, 0 without one
	Column int    `json:"column,omitempty"` // as Line
	// Spans are the cells of the path with its line and column. A wrapped path has
	// one for each row, from the top.
	Spans []LinkSpan `json:"spans"`
}

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.PanePaths.revision": "revision of the screen frame that the cells belong to",
		"api.PanePaths.paths":    "paths that exist on the server's machine",
		"api.PanePaths.partial":  "some may be missing: just being drawn, a slow file system or too many",
		"api.PanePath.path":      "full path, untrusted",
		"api.PanePath.kind":      "dir, or file for anything else",
		"api.PanePath.line":      "line named behind the path, from 1",
		"api.PanePath.column":    "column named behind the line, from 1",
		"api.PanePath.spans":     "cells of the path, one for each row it is on",
	})
	values["api.PanePath.kind"] = []string{FileKindFile, FileKindDir}
}
