package look

import (
	"errors"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// RepoName is what a repository of git.repos is called: the folder of the space, root, and one around it by their
// names, the others by their path.
func RepoName(root, repo string) string {
	name := root
	for part := range strings.SplitSeq(repo, "/") {
		switch part {
		case "":
		case "..":
			name = parentOf(name)
		default:
			return repo
		}
	}
	return BaseName(name)
}

// BaseName is the last part of a path of any system.
func BaseName(path string) string {
	trimmed := strings.TrimRight(path, `/\`)
	if i := strings.LastIndexAny(trimmed, `/\`); i >= 0 {
		return trimmed[i+1:]
	}
	if trimmed == "" {
		return path
	}
	return trimmed
}

func parentOf(path string) string {
	trimmed := strings.TrimRight(path, `/\`)
	i := strings.LastIndexAny(trimmed, `/\`)
	if i <= 0 {
		return path[:min(len(path), 1)]
	}
	return trimmed[:i]
}

// Reason is what the server said, without its code.
func Reason(err error) string {
	var e *proto.Error
	if errors.As(err, &e) && e.Message != "" {
		return e.Message
	}
	return err.Error()
}
