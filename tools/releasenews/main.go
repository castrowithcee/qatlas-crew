// Command releasenews makes a release fail without news for its version, and writes the files that are published.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/news"
)

func main() {
	version := flag.String("version", "", "version tag of the release")
	out := flag.String("out", "", "folder for news.md and notes.md, only checks without one")
	flag.Parse()
	if err := run(news.Text, *version, *out); err != nil {
		fmt.Fprintln(os.Stderr, "releasenews:", err)
		os.Exit(1)
	}
}

// run writes the whole file, which the program of an earlier version loads, and the section of version, which is
// the text of the release.
func run(text, version, out string) error {
	releases := news.Parse(text)
	at := slices.IndexFunc(releases, func(r news.Release) bool { return r.Version == version })
	if at < 0 || !slices.ContainsFunc(releases[at].Lines, func(l string) bool { return l != "" && !strings.HasPrefix(l, "#") }) {
		return fmt.Errorf("internal/news/news.md has no news for %s. Add a section \"## %s\" with its news",
			version, version)
	}
	if out == "" {
		return nil
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "news.md"), []byte(text), 0o644); err != nil {
		return err
	}
	notes := strings.Join(releases[at].Lines, "\n") + "\n"
	return os.WriteFile(filepath.Join(out, "notes.md"), []byte(notes), 0o644)
}
