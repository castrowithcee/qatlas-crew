// Package buildinfo holds the program version.
package buildinfo

// Version is overridden at link time with -ldflags "-X".
var Version = "dev"
