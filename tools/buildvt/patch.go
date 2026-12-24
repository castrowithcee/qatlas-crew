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
}, {
	// Clears screen and history but keeps the line with the cursor, without
	// feeding bytes to the parser. All four edits adapted from herdr's
	// libghostty-vt patch 0006, Copyright herdr contributors, Apache-2.0
	// (see THIRD_PARTY_NOTICES.md).
	name: "clear screen, declaration",
	file: "include/ghostty/vt/terminal.h",
	edits: []edit{{
		old: `GHOSTTY_API void ghostty_terminal_reset(GhosttyTerminal terminal);
`,
		new: `GHOSTTY_API void ghostty_terminal_reset(GhosttyTerminal terminal);

/**
 * Clear screen and history, retaining the cursor's soft-wrapped active line.
 * Does not alter the VT parser or write to the child process. Returns false
 * without changing the terminal on the alternate screen or for a NULL handle.
 * Otherwise returns true and moves the retained line to the top of the screen.
 */
GHOSTTY_API bool ghostty_terminal_clear_screen(GhosttyTerminal terminal);
`,
	}},
}, {
	name: "clear screen, export",
	file: "src/lib_vt.zig",
	edits: []edit{{
		old: `        @export(&c.terminal_reset, .{ .name = "ghostty_terminal_reset" });
`,
		new: `        @export(&c.terminal_reset, .{ .name = "ghostty_terminal_reset" });
        @export(&c.terminal_clear_screen, .{ .name = "ghostty_terminal_clear_screen" });
`,
	}},
}, {
	name: "clear screen, C API",
	file: "src/terminal/c/main.zig",
	edits: []edit{{
		old: `pub const terminal_reset = terminal.reset;
`,
		new: `pub const terminal_reset = terminal.reset;
pub const terminal_clear_screen = terminal.clearScreen;
`,
	}},
}, {
	name: "clear screen",
	file: "src/terminal/c/terminal.zig",
	edits: []edit{{
		old: `pub fn reset(terminal_: Terminal) callconv(lib.calling_conv) void {
`,
		new: `/// Clear output without feeding synthetic bytes into the child's VT stream.
pub fn clearScreen(terminal_: Terminal) callconv(lib.calling_conv) bool {
    const t: *ZigTerminal = (terminal_ orelse return false).terminal;
    if (t.screens.active_key == .alternate) return false;
    const screen = t.screens.active;

    var first = screen.cursor.y;
    while (first > 0) {
        const pin = screen.pages.pin(.{ .active = .{ .y = first } }).?;
        if (!pin.rowAndCell().row.wrap_continuation) break;
        first -= 1;
    }
    var last = screen.cursor.y;
    while (last + 1 < t.rows) {
        const pin = screen.pages.pin(.{ .active = .{ .y = last } }).?;
        if (!pin.rowAndCell().row.wrap) break;
        last += 1;
    }

    screen.clearSelection();
    if (last + 1 < t.rows) {
        screen.clearRows(.{ .active = .{ .y = last + 1 } }, null, false);
    }
    screen.eraseHistory(null);
    if (first > 0) screen.eraseActive(first - 1);
    screen.pages.pin(.{ .active = .{} }).?.rowAndCell().row.wrap_continuation = false;
    screen.scroll(.active);
    if (comptime lib.feature(.kitty_graphics)) {
        screen.kitty_images.delete(t.io(), screen.alloc, t, .{ .all = true });
    }
    t.flags.dirty.clear = true;
    return true;
}

pub fn reset(terminal_: Terminal) callconv(lib.calling_conv) void {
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
