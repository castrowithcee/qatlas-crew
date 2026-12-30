package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// groupPatience bounds the question for the accounts, which a directory in the network may answer.
	groupPatience = 10 * time.Second
	switchFile    = "/etc/nsswitch.conf"
	// sssPipe is where the accounts of SSSD come from. Many systems name it as a source although it does not run.
	sssPipe = "/var/lib/sss/pipes/nss"
)

// groupOfOthers reports whether somebody beside root and the user of this process belongs to the group, or may do so.
func groupOfOthers(ctx context.Context, gid int) bool {
	if runtime.GOOS != "linux" { // where groups hold groups, also of a directory
		return true
	}
	sources, err := os.ReadFile(switchFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) || !allListed(string(sources), sssRuns) {
		return true
	}
	ctx, stop := context.WithTimeout(ctx, groupPatience)
	defer stop()
	users, err := accounts(ctx, "passwd", string(sources))
	if err != nil {
		return true
	}
	groups, err := accounts(ctx, "group", string(sources))
	return err != nil || holdsOthers(users, groups, gid, os.Geteuid())
}

func sssRuns() bool {
	_, err := os.Lstat(sssPipe)
	return !errors.Is(err, fs.ErrNotExist)
}

// actions stand between the sources and say what to do after one of them.
var actions = regexp.MustCompile(`\[[^\]]*\]`)

// allListed reports whether the sources of accounts list everybody. A directory may keep some to itself.
func allListed(sources string, sss func() bool) bool {
	for line := range strings.Lines(sources) {
		line, _, _ = strings.Cut(line, "#")
		name, from, _ := strings.Cut(line, ":")
		if !slices.Contains([]string{"passwd", "group", "initgroups"}, strings.TrimSpace(name)) {
			continue
		}
		for _, one := range strings.Fields(actions.ReplaceAllString(from, " ")) {
			if one != "files" && one != "systemd" && (one != "sss" || sss()) {
				return false
			}
		}
	}
	return true
}

// accounts are the lines of a database such as /etc/passwd. A system without getent has them in that file alone.
func accounts(ctx context.Context, database, sources string) (string, error) {
	program, err := exec.LookPath("getent")
	if err != nil {
		program = "/usr/bin/getent"
	}
	out, err := exec.CommandContext(ctx, program, database).Output()
	if errors.Is(err, fs.ErrNotExist) && !strings.Contains(sources, "systemd") {
		out, err = os.ReadFile("/etc/" + database)
	}
	return string(out), err
}

// holdsOthers reads users and groups as in /etc/passwd and /etc/group. A group that is not there may hold anybody.
func holdsOthers(users, groups string, gid, me int) bool {
	trusted := map[string]bool{}
	for line := range strings.Lines(users) {
		fields := strings.Split(strings.TrimSpace(line), ":")
		if len(fields) < 4 {
			continue
		}
		id, err := strconv.Atoi(fields[2])
		if err == nil && (id == 0 || id == me) {
			trusted[fields[0]] = true
		} else if primary, wrong := strconv.Atoi(fields[3]); wrong != nil || primary == gid {
			return true
		}
	}
	found := false
	for line := range strings.Lines(groups) {
		fields := strings.Split(strings.TrimSpace(line), ":")
		if len(fields) < 4 || fields[2] != strconv.Itoa(gid) {
			continue
		}
		found = true
		for name := range strings.SplitSeq(fields[3], ",") {
			if name = strings.TrimSpace(name); name != "" && !trusted[name] {
				return true
			}
		}
	}
	return !found
}
