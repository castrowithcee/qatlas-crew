package server

import (
	"context"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Paths in terminals come from programs. On Windows the mere question whether
// such a path exists can sign in to another machine, so everything here decides
// from the text of the finished path, before the file system sees any of it.

// maxPathLinks is how many links a path may lead through.
const maxPathLinks = 40

// localPath returns p, seen from the folder dir, as a clean absolute path. It is
// "" if the path is none or could lead to another machine or a device. On Windows
// only paths on a drive pass.
func localPath(goos, dir, p string) string {
	if !api.PlainPath(p) || len(dir)+len(p) > maxDir {
		return ""
	}
	if goos == "windows" {
		return drivePath(dir, p)
	}
	if !strings.HasPrefix(p, "/") {
		if !strings.HasPrefix(dir, "/") {
			return ""
		}
		p = dir + "/" + p
	}
	p = path.Clean(p)
	// The system may mount what is asked for there from the machine it names.
	if strings.HasPrefix(p, "/net/") || strings.HasPrefix(p, "/Network/") {
		return ""
	}
	return p
}

func drivePath(dir, p string) string {
	dir, p = strings.ReplaceAll(dir, `\`, "/"), strings.ReplaceAll(p, `\`, "/")
	switch {
	case strings.HasPrefix(p, "//"): // also //?/ and //./
		return ""
	case onDrive(p):
	case !onDrive(dir): // a share, or not known
		return ""
	case strings.HasPrefix(p, "/"):
		p = dir[:2] + p
	default:
		p = dir + "/" + p
	}
	rest := path.Clean(p[2:])
	for _, name := range pathNames(rest) {
		if !plainName(name) {
			return ""
		}
	}
	return p[:2] + strings.ReplaceAll(rest, "/", `\`)
}

// onDrive takes a path with forward slashes.
func onDrive(p string) bool {
	return len(p) > 2 && p[1:3] == ":/" && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z')
}

var deviceName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|conin\$|conout\$|(com|lpt)[0-9¹²³]) *(\.|$)`)

// plainName reports whether Windows takes name as that of a file: not as a
// device or a stream, and without dropping its end.
func plainName(name string) bool {
	return !strings.ContainsAny(name, `:*?"<>|`) && !strings.HasSuffix(name, ".") && !strings.HasSuffix(name, " ") &&
		!deviceName.MatchString(name)
}

func pathNames(p string) []string {
	return strings.FieldsFunc(p, func(r rune) bool { return r == '/' })
}

var (
	urlLine = regexp.MustCompile(`^(.+?):([0-9]{1,9})(?::([0-9]{1,9}))?$`)
	urlMark = regexp.MustCompile(`^L?([0-9]{1,9})(?:[C:,]([0-9]{1,9}))?`)
)

// fileURL returns the path in a file URL, "" if it names another machine than
// host, with the line and column that it names in one way or another.
func fileURL(goos, raw, host string) (p string, line, column int) {
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "file") || u.User != nil || u.Opaque != "" ||
		u.Host != "" && !strings.EqualFold(u.Host, "localhost") && !strings.EqualFold(u.Host, host) {
		return "", 0, 0
	}
	p = u.Path
	if goos == "windows" {
		p = strings.TrimPrefix(strings.ReplaceAll(p, `\`, "/"), "/")
		if !onDrive(p) {
			return "", 0, 0
		}
	} else if !strings.HasPrefix(p, "/") {
		return "", 0, 0
	}
	m := urlMark.FindStringSubmatch(u.Fragment)
	if at := urlLine.FindStringSubmatch(p); at != nil {
		p, m = at[1], at[1:]
	}
	if m != nil {
		line, _ = strconv.Atoi(m[1])
		column, _ = strconv.Atoi(m[2])
	}
	return p, line, column
}

// lookup asks the file system about paths, for each folder and file once.
type lookup struct {
	goos     string
	lstat    PathStat
	readlink func(string) (string, error)
	seen     map[string]pathEntry
}

// PathStat is os.Lstat.
type PathStat func(string) (fs.FileInfo, error)

type pathEntry struct {
	found, dir, linked bool
	link               string
}

// find reports whether there is something at a path from localPath. It goes from
// folder to folder and follows links itself: one could lead to another machine.
func (l *lookup) find(ctx context.Context, p string) (dir, found bool) {
	at, names := l.split(p)
	e := l.look(ctx, at)
	for links := 0; len(names) > 0; {
		if !e.dir {
			return false, false
		}
		next := at + names[0]
		if e = l.look(ctx, next); !e.linked {
			at, names = next+l.separator(), names[1:]
			continue
		}
		target := localPath(l.goos, at, e.link)
		if links++; target == "" || links > maxPathLinks {
			return false, false
		}
		rest := names[1:]
		at, names = l.split(target)
		names = slices.Concat(names, rest)
		e = l.look(ctx, at)
	}
	return e.dir, e.found
}

func (l *lookup) separator() string {
	if l.goos == "windows" {
		return `\`
	}
	return "/"
}

// split returns the root of a path and the names below it.
func (l *lookup) split(p string) (root string, names []string) {
	if l.goos == "windows" {
		return p[:3], pathNames(strings.ReplaceAll(p[3:], `\`, "/"))
	}
	return "/", pathNames(p)
}

func (l *lookup) look(ctx context.Context, p string) pathEntry {
	if e, ok := l.seen[p]; ok || ctx.Err() != nil {
		return e
	}
	var e pathEntry
	if st, err := l.lstat(p); err == nil {
		e.found, e.dir = true, st.IsDir()
		// A junction of Windows is irregular, and so are files that are no links.
		if link := st.Mode()&fs.ModeSymlink != 0; link || st.Mode()&fs.ModeIrregular != 0 && !e.dir {
			target, err := l.readlink(p)
			e.linked, e.link = err == nil, target
			e.found = e.linked || !link
		}
	}
	l.seen[p] = e
	return e
}
