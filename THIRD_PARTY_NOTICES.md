# Third-party notices

## libghostty-vt

Terminal emulation core, built from the 1.1.0 release with the patches in `third_party/patches/libghostty-vt/`
and linked statically. The patched source is in `third_party/libghostty-vt/`.

- Source: <https://github.com/ghostty-org/ghostty>
- License: MIT, Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors, copy in `third_party/libghostty-vt/LICENSE`

The source contains simdutf 9.0.0 (`pkg/simdutf/vendor/`), Apache-2.0 or MIT, Copyright The simdutf authors, with
copies of both licenses there. Its UTF-8 decoder and that of uucode are based on the one of Bjoern Hoehrmann, MIT,
<https://bjoern.hoehrmann.de/utf-8/decoder/dfa/>.

Files of other projects in it that are not part of `qcrew` keep their notices in the files or beside them, among them
Fira Code (`pkg/freetype/res/`), SIL Open Font License 1.1, Copyright 2014-2021 The Fira Code Project Authors, and
stb_image (`src/stb/`), MIT or public domain.

## Packages of libghostty-vt

The packages that building libghostty-vt needs, unchanged in `third_party/libghostty-vt-deps/`, with a copy of
their licenses. The copy of Unicode-3.0 is in the folder of aro. All but aro are linked.

- <https://github.com/google/highway> 1.2.0: Apache-2.0 or BSD-3-Clause, Copyright (c) The Highway Project Authors
- <https://github.com/google/wuffs> 0.4.0-alpha.10: Apache-2.0 or MIT, Copyright 2023 The Wuffs Authors
- <https://github.com/jacobsandlund/uucode> 0.2.0: MIT, Copyright (c) 2026 Jacob Sandlund, with data of the Unicode
  Character Database under Unicode-3.0, Copyright Unicode, Inc.
- <https://codeberg.org/ziglang/translate-c> 2.0.0: MIT, Copyright (c) Zig contributors
- <https://github.com/Vexu/arocc> 0.0.0: MIT, Copyright (c) 2021 Veikka Tuominen, with data under Unicode-3.0, Copyright
  Unicode, Inc.

## cc-safety-net

Detection of dangerous commands of coding agents, the unchanged 2.12.5 release in `third_party/cc-safety-net/`.
`qcrew` embeds its `dist/bin/` and its license.

- Source: <https://github.com/kenryu42/cc-safety-net>
- License: MIT, Copyright (c) 2026 J Liew, copy in `third_party/cc-safety-net/LICENSE`

## go.mitchellh.com/libghostty

Go bindings for libghostty-vt, pinned to commit `cb560b30038f`.

- Source: <https://go.mitchellh.com/libghostty>
- License: MIT, Copyright (c) 2026 Mitchell Hashimoto

## go.yaml.in/yaml/v3

YAML parser for the settings file, version 3.0.6.

- Source: <https://github.com/yaml/go-yaml>
- License: MIT and Apache-2.0, Copyright (c) 2006-2011 Kirill Simonov, Copyright (c) 2011-2019 Canonical Ltd

## github.com/creack/pty

Pseudoterminal handling on Linux and macOS, version v1.1.24.

- Source: <https://github.com/creack/pty>
- License: MIT, Copyright (c) 2011 Keith Rarick

## github.com/spf13/cobra, github.com/spf13/pflag and github.com/inconshreveable/mousetrap

Command line of the control commands, through `qatlas-kit`, versions v1.10.2, v1.1.0 and v1.1.0.

- Source: <https://github.com/spf13/cobra>, <https://github.com/spf13/pflag>,
  <https://github.com/inconshreveable/mousetrap>
- License: Apache-2.0, Copyright 2013-2023 The Cobra Authors (cobra); BSD-3-Clause, Copyright (c) 2012 Alex Ogier, The
  Go Authors (pflag); Apache-2.0, Copyright 2022 Alan Shreve (mousetrap)

## github.com/ncruces/zenity and golang.org/x/image

File dialogs of Windows, macOS and Linux, versions v0.10.15 and v0.49.0. On Linux they come from `zenity`, `matedialog`
or `qarma`, which are not part of this program.

- Source: <https://github.com/ncruces/zenity>, <https://cs.opensource.google/go/x/image>
- License: MIT, Copyright (c) 2019-2026 Nuno Cruces (zenity); BSD-3-Clause, Copyright 2009 The Go Authors (image)

## golang.org/x/term

Terminal handling, used by `qatlas-kit`, version v0.49.0.

- Source: <https://cs.opensource.google/go/x/term>
- License: BSD-3-Clause, Copyright 2009 The Go Authors

## github.com/pkg/sftp and github.com/kr/fs

Reading and saving files through the SFTP service of OpenSSH that sudo starts, versions v1.13.13 and v0.1.0.

- Source: <https://github.com/pkg/sftp>, <https://github.com/kr/fs>
- License: BSD-2-Clause, Copyright (c) 2013, Dave Cheney (sftp); BSD-3-Clause, Copyright (c) 2012 The Go Authors (fs)

## herdr

Terminal multiplexer whose behavior qcrew follows. The PowerShell prompt hook that reports the directory
(`internal/pty/shell.go`) is adapted from it. The environment variables set and removed for programs in a
pane, the kill stages and the input queue size in `internal/pty` follow herdr, as do the Windows rules for the `cmd.exe`
command tail, malformed environment entries and directories on `PATH`, with their test cases, from herdr's patches to
portable-pty. The rule for session names and the start of the server through WMI from a Windows job and
through launchd on macOS in `internal/session`, and the rules that encode keys, mouse events and pasted text for programs
(`internal/vt/input_*.go`), follow it as well. qcrew adapts test cases (`internal/vt/herdr_test.go`,
`clear_test.go` and `input_*_test.go`) and the libghostty-vt source patches for cursor hyperlinks across page changes
and for clearing the screen (`third_party/patches/libghostty-vt/`) from it. The rule that only palette colors a program redefined
are sent as RGB (`internal/vt/colors.go`) follows it. The image limits and the choice of images kept
outside the view (`internal/vt/images.go`, `imageview.go`) follow it, as do the limits of the image frames and the
list of kept images beside the placements (`internal/proto/images.go`). Which images a client keeps while they are out
of view (`internal/server/images.go`) follows it too, with test cases from it (`images_test.go`). Which cells a
hovered hyperlink covers (`internal/ui/links.go`) follows it as well.

The rules for the sessions that integrations report (`internal/agent/session.go`), with their test cases
(`internal/agent/session_test.go`), follow it as well. So do the integrations (`internal/agent/integration`): the hook
scripts, the plugins for Pi, OMP, Hermes, OpenCode and Kilo (`assets`), with the test cases of the OpenCode plugins
(`testdata`), the change of the plugin list of Hermes, the entries in the settings of the agents, what the hook input is
filtered by, the look into the sessions of Devin, which systems an integration is offered on, the states, which agent
versions and events report a state and when a reported state wins over the screen (`internal/agent/tracker.go`), with
test cases.

Finding the agent in a pane and following its status in `internal/agent` (`identify.go`, `tracker.go`, `signals.go`)
follows it too: the ways through wrappers, the intervals and grace periods, the order of the sources and the reader for
titles and progress reports. So does the order of urgency in `internal/api`. The form of
`qcrew api schema` and `qcrew api snapshot` follows its `api` commands. The test cases in
`internal/agent/identify_test.go` and `internal/vt/status_test.go` are adapted from it.

Keeping an agent that job control has moved out of the foreground (`internal/agent/job.go`, `internal/pty/place_unix.go`),
what counts as finished work, reading the end of the output while a pane is scrolled back and taking a tab for unseen
while the terminal has no focus (`internal/server/agent.go`) follow it as well, with test cases
(`internal/agent/job_test.go`, `internal/pty/place_unix_test.go`, `internal/server/agent_place_test.go`).

The word rules of a double click and the word and paragraph motions of copy mode in `internal/vt` (`word.go`,
`copymotion.go`) and dragging by words (`drag.go`) follow herdr, with test cases for selection, search and motions
(`herdr_select_test.go`). The test cases for the edges, neighbors and zoom of panes (`internal/state/query_test.go`) are adapted from it, as are those for replacing a tab by a layout and for where its
panes start (`internal/server/layout_herdr_test.go`). The limits of panes and depth of a layout follow it. The server follows herdr in what input does to a scrolled back pane, where PageUp and PageDown
and the wheel go, the focus reports, the column left to the scrollbar and the frames around panes (`internal/server`,
`internal/state`). What a space tells about its repository and how often it is read (`internal/server/gitinfo.go`)
follow it too. The rules for notifications and the ways they take, including the escape sequences for terminals
(`internal/notify`), and the settings for them follow it as well. Notifications of programs (`internal/server/notify.go`)
follow it too, and their server tests (`internal/server/notify_test.go`) adapt test cases from herdr. What a client in
the background is kept out of and when its return leaves the size of a tab alone (`internal/server/background.go`)
follow it, and tests of that (`internal/server/background_test.go`) adapt test cases from it.

The user interface (`internal/ui`) takes the keys after the prefix, the titles in the frames, the look and the math of the
scrollbar (`scrollbar.go`), the limits for dragging a border, what a press or the wheel focuses, and selecting,
copying and scrolling with the mouse (`selection.go`) and the hint after it or after a refusal (`copied.go`) from herdr. The tab row (`tabbar.go`, `tabs.go`) follows it in
the names of tabs, the overflow, the wheel, dragging and renaming. The sidebar (`sidebar*.go`) takes its measures, the
content of its rows, the sorting, scrolling, folding and dragging, the strip it leaves when hidden and what is remembered
from herdr, with a test case for its lists.
The headings of the machines (`hosts.go`) show name and state as herdr does (`src/client/shell/endpoint_sidebar.rs`),
and collapse like there (`hostfold.go`, `src/client/shell/endpoint_navigation.rs`, `workspace_navigation.rs`). That an
attempt to connect which a person asked for tells how it went (`signin.go`) is from
`src/client/shell/machine_diagnostics.rs`.
The context menus, the global menu and the questions about names and closing (`context.go`, `dialogs.go`) follow
its entries and rules. So do the worktree entries
(`worktree.go`). The narrow view (`narrow.go`, `switcher.go`) takes its head and switcher
from herdr (`src/client/shell/mobile.rs`). The `Go to` window (`goto.go`) follows its navigator
(`src/client/shell/aggregate_navigation.rs`, `overlay_input.rs`), with test cases from it (`goto_test.go`,
`src/client/shell/tests/copy.rs`).

The settings of the mouse, with the keys that send a right click to the program, and what `mouse_capture` turns off
(`internal/config/mouse.go`, `internal/ui/mousesettings.go`), as well as the delay and corner of messages, follow
herdr too.

The settings of the panes (`internal/config/panes.go`), their borders (`internal/state/frames.go`), and the lines
between groups, their junctions and where they are dragged (`internal/ui/groups.go`) follow herdr as well.

The settings of the sidebar (`internal/config/sidebar.go`), the symbols of `status_indicators`, how the widths bound
each other and which of a dragged and a configured width or state counts (`internal/ui/sidebar.go`,
`sidebar_file.go`), and the settings for the name of a new space, closing without a question and redrawing on focus
follow herdr too.

The actions, their default keys and names, the syntax of own bindings (`internal/config/actions.go`, `keys.go`,
`keymap.go`) and the keys of copy mode (`internal/ui/copymode.go`) follow it too, as does marking and counting what
its search finds (`internal/vt/find.go`).

Own commands, their fields and environment and the size and place of a popup (`internal/config/commands.go`,
`internal/server/command.go`, `internal/ui/commands.go`) follow it as well.

The keys of a shell in the one-line input fields and their word boundaries (`internal/ui/line`) follow herdr
(`src/client/shell/text_editor.rs`), with its test cases. Navigate mode (`internal/ui/navigate.go`,
`internal/config/navigate.go`) follows herdr (`src/client/shell/input.rs`, `workspace_navigation.rs`,
`src/config/keybinds.rs`), and so do where a dragged tab goes and its mark (`internal/ui/tabdrag.go`).

The title of the window, its placeholders and what is dropped from the title of a program (`internal/config/title.go`,
`internal/ui/title.go`) follow it, with test cases.

Naming, starting and prompting agents follows herdr: the rule for names (`internal/state/agentname.go`), when an agent
loses its name (`internal/server/agentname.go`), the programs of the agents (`internal/agent/launch.go`), the wait for the
shell and the agent (`agentstart.go`), the command lines for shells on Windows (`shellcommand.go`), the pauses, the special
cases for Copilot and Codex and the wait after a prompt (`agentprompt.go`), and the commands (`internal/cli/agentdrive.go`),
with test cases from it (`agentname_test.go`, `agentstart_test.go`, `agentprompt_test.go`,
`internal/cli/agentdrive_unix_test.go`). The skill for agents (`skills/qcrew/SKILL.md`) follows the structure and several rules of
its skill (`skills/herdr/SKILL.md`).

The places a pane moves to, the refusal to move out of or into a zoomed tab (`internal/state/move.go`) and the action
that goes to the last used pane follow it as well.

The automatic name of a space (`internal/server/names.go`) follows herdr.

The suggested branch name and folder of a new worktree (`internal/server/worktree_name.go`) follow herdr. The
`qcrew worktree` commands (`internal/cli/worktree.go`) follow its arguments, with test cases from it
(`worktree_test.go`, from `tests/cli/workspace.rs`).

The directory of saved machines, the check of an SSH target, the options of ssh, the skipping of what a login shell
writes and the telling apart of ssh failures (`internal/remote`) follow herdr (`src/client/endpoint/catalog.rs`,
`src/remote/args.rs`, `src/remote/attach.rs`), with test cases. The commands for saved machines, their default
label and the options of `--remote` follow it too (`src/cli/machine.rs`, `src/remote/args.rs`), with test cases.
The installation of `qcrew` on another machine (`internal/remote/install.go`, `internal/remote/install_posix.go`,
`internal/remote/setup`, `internal/cli/machine_install.go`) follows it as well (`src/remote/attach.rs`). So do the
way to tell a target with Windows from others (`internal/remote/shells.go`) and to run scripts and programs through
PowerShell there (`internal/remote/powershell.go`), with test cases.
Keeping the connections to several machines (`internal/client/machines`) follows it as well: the delays between attempts,
what a short connection leaves of them, what waking up changes, when a silent connection counts as lost and what changes
of the directory leave alone (`src/client/endpoint/supervisor.rs`, `health.rs`, `registry.rs`,
`src/client/catalog_reload.rs`), with test cases.
Reading an image from the clipboard of each system, telling its type, finding the path of a dropped file and when an
image goes to another machine (`internal/clipboard/image.go`, `image_windows.go`, `dib.go`,
`internal/api/pasteimage.go`, `internal/ui/imagepaste.go`) follow herdr (`src/client/clipboard_images.rs`,
`src/platform/linux.rs`, `macos.rs`, `windows.rs`, `windows/clipboard_image.rs`), with test cases.
The server tests of the terminal colors (`internal/server/theme_test.go`) adapt test cases from herdr
(`src/app/theme_sync/tests.rs`). The wait of the client for the background after a change between light and dark,
with the cases of its test, and which terminals are asked for their palette (`internal/ui/colorreport.go`) follow
herdr (`src/app/theme_sync.rs`, `src/app/theme_sync/tests.rs`, `src/platform`).

The colors of the themes that the kit does not have (`internal/ui/look/schemes.go`) are taken from herdr, and the
queries for light and dark of the terminal (`internal/ui/appearance`) follow it.

The default cell size and the size of a pseudoterminal in pixels (`internal/pty/pty.go`) and how a cell size follows
from the pixels of a window (`internal/ui/cell.go`) follow herdr (`src/client/terminal_geometry.rs`,
`src/pty/fd.rs`). So does the mouse in pixels: when the mode of the user's terminal is on
(`internal/ui/pixelmouse.go`) and where a pixel lands in a pane (`internal/vt/input_mouse.go`), with a test case
(`src/client/terminal_setup.rs`, `src/input/mouse.rs`).

The commands on agents (`internal/cli/agent.go`), how their target is found and what ends a wait for a status
(`internal/server/agentcmd.go`, `agentwait.go`), and the forms and output of `agent explain` (`internal/cli/explain.go`,
`internal/agent/explain_output.go`), follow herdr (`src/cli/agent.rs`, `src/cli/agent/bindings.rs`,
`src/app/terminal_targets.rs`, `src/app/api/agents.rs`, `src/api/wait.rs`), with test cases
(`internal/server/agentwait_test.go`, `internal/cli/agent_test.go`; `tests/cli/agent_wait.rs`, `tests/cli/agents.rs`).

The commands `status` (`internal/cli/status.go`), `config check` and `config reset-keys` (`internal/cli/configcmd.go`,
`internal/config/reset.go`), `agent rules` and `agent reload-rules` (`internal/cli/rulescmd.go`) follow herdr
(`src/cli/status.rs`, `src/cli.rs`, `src/cli/server.rs`), with test cases (`internal/config/reset_test.go`;
`src/config/io.rs`, `tests/cli/workspace.rs`).

The stable path for the SSH agent of the attached clients (`internal/server/sshagent.go`) follows herdr
(`src/platform/ssh_agent.rs`).

The test that `qcrew completion zsh` prints its script without starting a session (`internal/cli/completion_test.go`)
follows herdr (`tests/cli/surface.rs`).

The key names of `qcrew pane keys` (`internal/cli/keys.go`) follow herdr, with test cases from it.

The commands on the terminal of a single pane follow herdr: the connections and their takeover
(`internal/server/terminal.go`), their input and scrolling (`terminal_input.go`), the window title of scripts
(`title.go`), the JSON lines of `terminal session` (`internal/cli/terminal_session.go`) and the keys of
`terminal attach` (`attach_input.go`), with test cases from `src/client/attach.rs` and
`src/client/terminal_sessions.rs` (`terminal_input_test.go`).

Asking the user's terminal for every key as an escape code while the focused program wants that and releasing held
keys (`internal/ui/keyboard.go`) follow herdr (`src/client/shell_runtime.rs`, `src/client/shell/input.rs`), with test
cases from `src/raw_input.rs` (`keyboard_test.go`).

Telling keys from terminal sequences in the records of a Windows console and what such a record means
(`internal/ui/console.go`, `consolekey.go`) follow herdr (`src/client/input/windows_vti.rs`), with test cases from it
(`console_test.go`, `consolekey_test.go`).
The choice of the shell of a new pane, with its login mode (`internal/pty/shell.go`), the folder of the program in the
foreground (`internal/pty/term_unix.go`) and the settings `default_shell`, `shell_mode` and `new_cwd`
(`internal/config/terminal.go`, `internal/server/newpane.go`) follow herdr (`src/pane.rs`, `src/app/creation.rs`,
`src/config/model.rs`), with test cases from it (`internal/pty/shell_test.go`, `internal/config/terminal_test.go`).

What scripts report about panes and spaces (`internal/api/metadata.go`, `internal/server/metadata.go`) follows herdr
(`src/app/api/panes.rs`, `workspaces.rs`, `src/metadata_tokens.rs`, `src/terminal/metadata.rs`), with test cases from
`src/metadata_tokens.rs` (`metadata_test.go`), as does giving up what an integration reported
(`internal/agent/release.go`, with a test case from `src/terminal/state.rs`).

How the cursor of the user's terminal is placed, drawn and settled (`internal/ui/hostcursor.go`, `cursorout.go`,
`settle.go`) follows herdr (`src/pane/cursor.rs`, `src/protocol/render_ansi.rs`), with test cases from it and from
`src/client/tests/mod.rs` (`cursor_test.go`, `cursorout_test.go`, `settle_test.go`), as does the switch of the Korean
input method on Windows (`internal/ui/inputsource_windows.go`, `src/platform/windows.rs`).

The commands that continue the conversation of an agent after a restart (`internal/agent/resume.go`), which pane
continues it and the pause between two agents (`internal/server/resume.go`) and the settings `resume_agents` and
`resume_agents_delay_ms` (`internal/config/resume.go`) follow herdr (`src/agent_resume.rs`, `src/persist/restore.rs`,
`src/app/agent_resume.rs`, `src/config/model.rs`), with test cases from it (`internal/agent/resume_test.go`,
`internal/server/resume_test.go`).

- Source: <https://github.com/herdrdev/herdr>
- License: Apache-2.0, Copyright herdr contributors

## Terminal color schemes

The 16 terminal colors in `internal/ui/look/programs.go` are those of the schemes below. Apart from Solarized they are
taken from [iTerm2-Color-Schemes](https://github.com/mbadolato/iTerm2-Color-Schemes) at commit
`470683d5e5b58a28a15a243c8fef868abef3940f`, MIT, Copyright (c) 2011 to Present Mark Badolato.

- Tokyo Night, <https://github.com/folke/tokyonight.nvim>, Apache-2.0, Copyright Folke Lemaitre
- Dracula, <https://github.com/dracula/dracula-theme>, MIT, Copyright (c) 2023 Dracula Theme
- Gruvbox, <https://github.com/morhetz/gruvbox>, MIT, Copyright (c) Pavel Pertsev
- Solarized, <https://github.com/altercation/solarized>, MIT, Copyright (c) 2011 Ethan Schoonover
- Kanagawa, <https://github.com/rebelot/kanagawa.nvim>, MIT, Copyright (c) 2021 Tommaso Laurenzi
- Vesper, <https://github.com/raunofreiberg/vesper>, MIT, Copyright (c) 2023 Rauno Freiberg

The MIT License, under which all of these but Tokyo Night come:

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

## Tabler Icons

The icons of the tab row are pictures that `qatlas-kit` (`tui/icons`) embeds, scaled from SVG files of Tabler Icons
v3.59.0 and reduced to their opacity. The other icon pictures of that package are embedded with them. The Nerd Font
glyphs are code points only, no font data is included.

- Source: <https://github.com/tabler/tabler-icons>
- License: MIT, Copyright (c) 2020-2026 Paweł Kuna

## golang.org/x/crypto

SSH signature checks of releases, version v0.62.0.

- Source: <https://cs.opensource.google/go/x/crypto>
- License: BSD-3-Clause, Copyright 2009 The Go Authors

## golang.org/x/sys

System calls, version v0.51.0.

- Source: <https://cs.opensource.google/go/x/sys>
- License: BSD-3-Clause, Copyright 2009 The Go Authors

## herdr agent detection rules

The 22 rule files in `internal/agent/manifests/` are copied unchanged from herdr 0.9.5, `antigravity.toml` as
`agy.toml` and `github-copilot.toml` as `copilot.toml`. They decide the status of an
agent from what its terminal shows. The Rust-specific parts of their regular expressions are translated to Go in
`internal/agent/pattern.go`, the files themselves are not edited.

- Source: <https://github.com/herdrdev/herdr>, `src/detect/manifests/`
- License: Apache-2.0, copy in `internal/agent/manifests/LICENSE`

## github.com/pelletier/go-toml/v2

TOML reader for the detection rule files, version v2.4.3.

- Source: <https://github.com/pelletier/go-toml>
- License: MIT, Copyright (c) 2021 - 2023 Thomas Pelletier

## Microsoft ConPTY runtime

`conpty.dll` and `OpenConsole.exe` from the package Microsoft.Windows.Console.ConPTY, version 1.24.260710001, embedded
in the Windows program and written to the cache folder of Qatlas Crew. `just deps` fetches them with checksums.
`OpenConsole.exe` contains third-party components, listed with their licenses in the `NOTICE.md` of the source release.

- Source: <https://github.com/microsoft/terminal/releases/tag/v1.24.11911.0>
- Notices: <https://github.com/microsoft/terminal/blob/v1.24.11911.0/NOTICE.md>
- License: MIT, Copyright (c) Microsoft Corporation

## charm.land/bubbletea/v2

Runtime of the terminal user interface: input, screen updates and the state of the terminal, version v2.4.1.

- Source: <https://github.com/charmbracelet/bubbletea>
- License: MIT, Copyright (c) 2020-2026 Charmbracelet, Inc.

## charm.land/lipgloss/v2

Styles of the widgets the areas draw, version v2.1.1.

- Source: <https://github.com/charmbracelet/lipgloss>
- License: MIT, Copyright (c) 2021-2026 Charmbracelet, Inc.

## github.com/alecthomas/chroma/v2 and github.com/dlclark/regexp2/v2

Syntax colors of the file view, through `qatlas-kit`, versions v2.27.0 and v2.2.1.

- Source: <https://github.com/alecthomas/chroma>, <https://github.com/dlclark/regexp2>
- License: MIT, Copyright (C) 2017 Alec Thomas (chroma); MIT, Copyright (c) Doug Clark (regexp2)

## github.com/yuin/goldmark

Parser of Markdown, through `qatlas-kit`, version v1.8.8.

- Source: <https://github.com/yuin/goldmark>
- License: MIT, Copyright (c) 2019 Yusuke Inuzuka

## mvdan.cc/sh/v3

Parser of sh, bash and zsh, through `qatlas-kit`, version v3.15.0.

- Source: <https://github.com/mvdan/sh>
- License: BSD-3-Clause, Copyright (c) 2016, Daniel Martí

## github.com/charmbracelet/ultraviolet

Cells and styles on which Bubble Tea draws, pinned to commit `39a299002c94`.

- Source: <https://github.com/charmbracelet/ultraviolet>
- License: MIT, Copyright (c) 2025 Charmbracelet, Inc

## github.com/charmbracelet/x

Helpers for escape sequences and character widths (`ansi` v0.12.2), the terminal mode (`term` v0.2.2, `termios` v0.1.1)
and Windows consoles (`windows` v0.2.2).

- Source: <https://github.com/charmbracelet/x>
- License: MIT, Copyright (c) 2023 Charmbracelet, Inc.

## Modules used by Bubble Tea

- <https://github.com/charmbracelet/colorprofile> v0.4.3: MIT, Copyright (c) 2020-2024 Charmbracelet, Inc
- <https://github.com/bits-and-blooms/bitset> v1.30.1: BSD-3-Clause, Copyright (c) 2014 the bitset authors
- <https://github.com/clipperhouse/displaywidth> v0.11.0: MIT, Copyright (c) 2025 Matt Sherman
- <https://github.com/clipperhouse/uax29> v2.7.0: MIT, Copyright (c) 2020 Matt Sherman
- <https://github.com/lucasb-eyer/go-colorful> v1.5.0: MIT, Copyright (c) 2013 Lucas Beyer
- <https://github.com/mattn/go-runewidth> v0.0.34: MIT, Copyright (c) 2016 Yasuhiro Matsumoto
- <https://github.com/muesli/cancelreader> v0.2.2: MIT, Copyright (c) 2022 Erik Geiser and Christian Muehlhaeuser
- <https://github.com/rivo/uniseg> v0.4.7: MIT, Copyright (c) 2019 Oliver Kuederle
- <https://github.com/xo/terminfo> v1.0.0: MIT, Copyright (c) 2016 Anmol Sethi
- <https://cs.opensource.google/go/x/sync> v0.25.0: BSD-3-Clause, Copyright 2009 The Go Authors
