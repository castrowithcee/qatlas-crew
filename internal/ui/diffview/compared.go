package diffview

// Compared is the diff of two files that were read to show how they differ, not one that git made. Name names the
// file, Left and Right say where each one is. All are untrusted.
type Compared struct {
	Name, Left, Right string
	Diff              Diff
}
