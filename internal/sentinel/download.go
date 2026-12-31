package sentinel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/extprogram"
	"github.com/castrowithcee/qatlas-kit/fileretry"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// Offer is what Crew asks about before it downloads Node.js.
type Offer struct {
	Version, URL string
	Dir          string // the folder it goes into
	Size         int64  // of the download in bytes
}

// NodeOffer returns what Crew can download on this system, false if it has nothing for it.
func NodeOffer(l store.Layout) (Offer, bool) {
	s, ok := source()
	return Offer{Version: NodeRelease.Version, URL: s.URL, Dir: l.Tools(), Size: s.MaxBytes}, ok
}

// ShortDir writes dir with "~" for home.
func ShortDir(dir, home string) string {
	if rest, ok := strings.CutPrefix(dir, home+string(filepath.Separator)); ok && home != "" {
		return "~" + string(filepath.Separator) + rest
	}
	return dir
}

func source() (extprogram.Source, bool) {
	s, ok := NodeRelease.Sources[extprogram.Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}]
	return s, ok
}

// versionDir is the name the kit gives the folder of a version.
var versionDir = regexp.MustCompile(`^(.+)-[0-9a-f]{16}$`)

// downloadedNodes are the programs of the Node.js that Crew downloaded and that are recent enough, the version it
// brings now first. It starts and writes nothing.
func downloadedNodes(l store.Layout) []string {
	s, ok := source()
	dir, err := filepath.Abs(filepath.Join(l.Tools(), NodeRelease.Name))
	if !ok || err != nil {
		return nil
	}
	entries, _ := os.ReadDir(dir)
	current := currentDir(s)
	var out []string
	for _, e := range slices.Backward(entries) {
		m := versionDir.FindStringSubmatch(e.Name())
		if m == nil || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		major, _, _ := strings.Cut(m[1], ".")
		if v, err := strconv.Atoi(major); err != nil || v < minNodeMajor {
			continue
		}
		path := filepath.Join(dir, e.Name(), filepath.FromSlash(strings.ReplaceAll(s.Path, NodeRelease.Version, m[1])))
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		if e.Name() == current {
			out = slices.Insert(out, 0, path)
		} else {
			out = append(out, path)
		}
	}
	return out
}

func currentDir(s extprogram.Source) string {
	return NodeRelease.Version + "-" + strings.ToLower(s.SHA256[:min(len(s.SHA256), 16)])
}

// RenewalDue reports that Node.js runs from an earlier download, or would have to, and Crew now brings another
// version. The consent to that download holds for this one.
func RenewalDue(ctx context.Context, l store.Layout) bool {
	if len(downloadedNodes(l)) == 0 {
		return false
	}
	if _, found, err := extprogram.Find(l.Tools(), NodeRelease.Program); found || err != nil {
		return false
	}
	return pathNode(ctx).Err != nil
}

// DownloadNode fetches the Node.js of NodeRelease into the folder of Crew, unless it is there, starts it once and
// then removes other versions. One that does not start is removed again. Call it only with the consent of the user.
func DownloadNode(ctx context.Context, l store.Layout, progress func(done, total int64)) (Node, error) {
	dir, err := filepath.Abs(l.Tools())
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	if err != nil {
		return Node{}, fmt.Errorf("Node.js cannot be stored: %w", err)
	}
	path, err := extprogram.Ensure(ctx, dir, NodeRelease.Program,
		extprogram.Options{HTTPClient: NodeRelease.Client, Progress: progress})
	if err != nil {
		return Node{}, downloadError(dir, err)
	}
	n := probe(ctx, path)
	if n.Err != nil {
		s, _ := source()
		broken := filepath.Join(dir, NodeRelease.Name, currentDir(s))
		removed := "was removed"
		if err := discard(broken); err != nil {
			removed = "could not be removed from " + broken
		}
		if ctx.Err() != nil {
			return Node{}, downloadError(dir, ctx.Err())
		}
		hint := ""
		if runtime.GOOS == "linux" {
			hint = " It needs glibc, and a recent one, which for instance Alpine does not have."
		}
		return Node{}, fmt.Errorf("the downloaded Node.js does not run on this machine and %s.%s "+
			"Install Node.js %d or newer yourself: %w", removed, hint, minNodeMajor, n.Err)
	}
	// An old version that is still running may stay; the next download removes it.
	_ = extprogram.RemoveOthers(ctx, dir, NodeRelease.Program)
	n.Own = true
	return n, nil
}

// discard removes dir. Windows may hold a program for a moment after it has ended.
func discard(dir string) error {
	return fileretry.Do(func() error { return os.RemoveAll(dir) }, fileretry.Options{Transient: fileretry.Transient})
}

// downloadError says in words what the kit reports.
func downloadError(dir string, err error) error {
	var cause string
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		cause = "the download of Node.js was stopped"
	case errors.Is(err, extprogram.ErrPlatform):
		cause = fmt.Sprintf("there is no download for %s/%s, install Node.js %d or newer yourself",
			runtime.GOOS, runtime.GOARCH, minNodeMajor)
	case errors.Is(err, extprogram.ErrNetwork):
		cause = "Node.js could not be downloaded, check the network and try again"
	case errors.Is(err, extprogram.ErrChecksum):
		cause = "the downloaded file does not have the expected checksum, nothing was installed"
	case errors.Is(err, extprogram.ErrArchive):
		cause = "the downloaded archive cannot be unpacked, nothing was installed"
	case errors.Is(err, extprogram.ErrStorage):
		cause = "Node.js cannot be stored in " + dir + ", check the free space and the rights"
	default:
		cause = "Node.js could not be downloaded"
	}
	return fmt.Errorf("%s: %w", cause, err)
}

// DownloadedNode is the program of the Node.js that Crew downloaded, "" for none. It starts and writes nothing.
func DownloadedNode(l store.Layout) string {
	if paths := downloadedNodes(l); len(paths) > 0 {
		return paths[0]
	}
	return ""
}
