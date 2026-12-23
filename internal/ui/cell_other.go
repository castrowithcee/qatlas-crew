//go:build !unix

package ui

func windowPixels() (w, h int) { return 0, 0 }
