// Package vt is the only package that talks to libghostty.
package vt

import "go.mitchellh.com/libghostty"

// Version returns the version of the linked libghostty-vt.
func Version() string { return libghostty.Version() }
