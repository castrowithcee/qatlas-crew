//go:build !windows

package git

// changeWatch is only there on Windows. Elsewhere starting git costs little, and no system call watches a whole tree.
type changeWatch struct{}

func watchChanges(...string) *changeWatch { return nil }

func (*changeWatch) quiet() bool { return false }

func (*changeWatch) close() {}
