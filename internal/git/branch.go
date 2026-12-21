package git

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// Branch is a branch of the repository or the copy of one on a remote.
type Branch struct {
	// Name lacks refs/heads/, or refs/remotes/ for Remote.
	Name   string
	Remote bool
	// Current is the one that is checked out.
	Current bool
	// Upstream is the Name of the remote branch it follows, empty for none.
	Upstream string
	// Gone says that the upstream no longer exists. Ahead and Behind count the commits only this branch or only its
	// upstream has, and are 0 without one.
	Gone          bool
	Ahead, Behind int
	// Local is the name a remote branch gets here.
	Local string
	// When is the time of its last commit, and Subject the first line of that.
	When    time.Time
	Subject string
}

const (
	heads   = "refs/heads/"
	remotes = "refs/remotes/"
)

// Branches are all branches, those changed last first. It changes nothing.
func Branches(ctx context.Context, root string) ([]Branch, error) {
	out, err := run(ctx, root, nil, "for-each-ref", "--sort=-committerdate",
		"--format=%(refname)%00%(HEAD)%00%(upstream)%00%(symref)%00%(refname:lstrip=3)%00%(committerdate:unix)%00%(upstream:track,nobracket)%00%(contents:subject)",
		heads, remotes)
	if err != nil {
		return nil, err
	}
	var all []Branch
	for line := range strings.Lines(out) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\x00")
		// origin/HEAD only points to another one.
		if len(f) != 8 || f[3] != "" {
			continue
		}
		seconds, _ := strconv.ParseInt(f[5], 10, 64)
		b := Branch{Current: f[1] == "*", Upstream: strings.TrimPrefix(f[2], remotes), When: time.Unix(seconds, 0), Subject: f[7]}
		b.Ahead, b.Behind, b.Gone = track(f[6])
		if b.Name, b.Remote = strings.CutPrefix(f[0], remotes); b.Remote {
			b.Local = f[4]
		} else {
			b.Name = strings.TrimPrefix(f[0], heads)
		}
		all = append(all, b)
	}
	return all, nil
}

// track reads what git says of a branch against its upstream: "ahead 2, behind 1", one of the two, "gone" or nothing.
func track(text string) (ahead, behind int, gone bool) {
	for part := range strings.SplitSeq(text, ", ") {
		switch {
		case part == "gone":
			gone = true
		case strings.HasPrefix(part, "ahead "):
			ahead, _ = strconv.Atoi(strings.TrimPrefix(part, "ahead "))
		case strings.HasPrefix(part, "behind "):
			behind, _ = strconv.Atoi(strings.TrimPrefix(part, "behind "))
		}
	}
	return ahead, behind, gone
}
