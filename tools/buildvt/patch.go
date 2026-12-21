package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// sourcePatch replaces exact text in one file of the libghostty-vt source.
type sourcePatch struct {
	name, file string
	edits      []edit
}

type edit struct{ old, new string }

// patches are applied before every build. Changing them requires a new
// stamp suffix in main.go, so existing builds are rebuilt.
var patches = []sourcePatch{{
	// Moving the cursor with a link onto a page whose style table is full
	// grows that page, which frees the link the move still uses and crashes.
	// Adapted from herdr's libghostty-vt patch 0008, Copyright herdr
	// contributors, Apache-2.0 (see THIRD_PARTY_NOTICES.md).
	name: "cursor link across page replacement",
	file: "src/terminal/Screen.zig",
	edits: []edit{{
		old: `    if (self.cursor.hyperlink != null) {
        const old_page: *Page = self.cursor.page_pin.node.page();
        old_page.hyperlink_set.release(old_page.memory, self.cursor.hyperlink_id);
`,
		new: `    // A zero id means an outer pin change already released it.
    if (self.cursor.hyperlink != null and self.cursor.hyperlink_id != 0) {
        const old_page: *Page = self.cursor.page_pin.node.page();
        old_page.hyperlink_set.release(old_page.memory, self.cursor.hyperlink_id);
`,
	}, {
		old: `    // Update our pin to the new page
    self.cursor.page_pin.* = new;
`,
		new: `    // Update our pin to the new page
    self.cursor.page_pin.* = new;

    // Remember the heap link before style migration. Growing the
    // destination page replaces it and frees this object.
    const pre_style_link = self.cursor.hyperlink;
`,
	}, {
		old: `        // startHyperlink will try to free old hyperlinks, so set this
        // to null. We free it ourselves later since we're doing some
        // ref-counting shenanigans in this function.
        self.cursor.hyperlink = null;
`,
		new: `        // Page replacement during style migration already inserted this
        // link on the new page and freed the pre-move object.
        if (link != pre_style_link) return;

        // Clear both fields so startHyperlink doesn't try to end a link
        // through a null pointer. We free the old link ourselves below.
        self.cursor.hyperlink = null;
        self.cursor.hyperlink_id = 0;
`,
	}},
}}

// applyPatches applies every patch to the source tree in src. Each edit must
// match exactly once, so a changed upstream source fails the build.
func applyPatches(src string) error {
	for _, p := range patches {
		path := filepath.Join(src, filepath.FromSlash(p.file))
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		s := string(b)
		for i, e := range p.edits {
			if n := strings.Count(s, e.old); n != 1 {
				return fmt.Errorf("patch %q, edit %d: %d matches in %s, want 1", p.name, i+1, n, p.file)
			}
			s = strings.Replace(s, e.old, e.new, 1)
		}
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			return err
		}
	}
	return nil
}
