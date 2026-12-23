// The suggested branch name and folder of a new worktree follow herdr (src/worktree.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"strings"
)

const worktreePrefix = "worktree"

// branchSuggestion is a readable name such as worktree/calm-river-1a2b.
func branchSuggestion(seed uint64) string {
	adjectives := []string{"brave", "calm", "clear", "green", "lucky", "quiet", "rapid", "silver"}
	nouns := []string{"river", "cloud", "field", "forest", "harbor", "meadow", "stone", "valley"}
	adjective := adjectives[seed%uint64(len(adjectives))]
	noun := nouns[seed/uint64(len(adjectives))%uint64(len(nouns))]
	return fmt.Sprintf("%s/%s-%s-%04x", worktreePrefix, adjective, noun, seed&0xffff)
}

func newBranchSuggestion() string { return branchSuggestion(rand.Uint64()) }

// pathSlug is the name of a folder for a branch.
func pathSlug(branch string) string {
	var b strings.Builder
	dash := false
	for _, r := range branch {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r - 'A' + 'a')
		case dash:
			continue
		default:
			b.WriteByte('-')
			dash = true
			continue
		}
		dash = false
	}
	if slug := strings.Trim(b.String(), "-"); slug != "" {
		return slug
	}
	return worktreePrefix
}

// checkoutPath is the suggested folder of a worktree of the repository at main.
func (s *Server) checkoutPath(main, branch string) (string, error) {
	dir, err := s.worktreeDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, filepath.Base(main), pathSlug(branch)), nil
}
