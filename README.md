# Qatlas Crew

`qcrew` is a terminal tool for agentic work, built on the libghostty-vt terminal core. It runs on Linux, macOS and
Windows.

## Status

Early development. Sessions run in the background on all three systems, and `qcrew` shows them with spaces, tabs and
groups of tabs side by side.

## Installation

These commands install into your user folder, without administrator rights.

Linux and macOS:

```sh
curl -fsSL https://github.com/castrowithcee/qatlas-crew/releases/latest/download/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://github.com/castrowithcee/qatlas-crew/releases/latest/download/install.ps1 | iex
```

These install the newest stable release. A pre-release is installed by naming its version, here with the
invented `v1.0.0-rc.1`:

```sh
curl -fsSL https://github.com/castrowithcee/qatlas-crew/releases/download/v1.0.0-rc.1/install.sh | sh -s -- v1.0.0-rc.1
```

```powershell
$env:QCREW_VERSION = "v1.0.0-rc.1"; irm https://github.com/castrowithcee/qatlas-crew/releases/download/v1.0.0-rc.1/install.ps1 | iex
```

The program lands in `~/.local/bin/qcrew` on Linux and macOS and in `%LOCALAPPDATA%\Programs\qcrew\bin` on Windows;
the installer adds that folder to your `PATH` if needed. Before it installs anything, it checks the signature of
`checksums.txt` against the release key built into it and the SHA-256 of the archive. This needs `ssh-keygen`,
part of OpenSSH.

To bring in a new version this way, run the command again and then `qcrew`: it replaces the server of the session you
open by one of the new version, and all programs in it go on, see [Sessions](#sessions).

### Updating

```sh
qcrew update           # install the newest release of your channel, asks first
qcrew update --check   # only show whether there is one
```

`qcrew update` checks the same signature and checksum with the key built into the installed program and tries whether
the new version runs on your machine. Only then does it replace the program. If that fails, the version you have stays.
Afterwards it replaces the servers of the running sessions, and their programs go on, so you can also start it inside a
pane. Open windows come back by themselves with the new version. Those of v0.2.0 and older end once, and `qcrew` opens
the session again. If a session could not be restarted, the message names the command that tries again. `--yes` answers
the question in scripts.

When there is a newer version, the status line offers the update, `Qatlas Crew` in the menu row shows `↑` and its menu
has `Update to VERSION...`, also in the narrow view. It shows what is new since the version you have. After `Update
now`, the client leaves the session, updates like `qcrew update` and opens the session again with the new version. If
that fails, you read why and return to the session with the version you have. Without a newer version, the menu has
`Check for updates...`, which asks the release server at once. After an update, what is new shows once on its own and
then under `What's new` in the menu.

The setting `Versions` under `Updates`, `update_channel` in `config.yaml`, chooses the channel: `stable`, the default,
or `preview`, which also takes release candidates, the newer of both. It holds for the look, `qcrew update` and what is
new. Going back to `stable` never installs an older version.

With `Install new versions` (`update_auto: true`, off by default) `qcrew` installs a new version when it starts, before
it opens the session, and the programs of running sessions go on. A window that is already open only offers it. If the
update fails or takes too long, or you press `ctrl+c`, the session opens with the version you have and says why; the
same version is tried again after a day at the earliest. Scripts and servers never update this way, and with `--remote`
only the program of your machine does. The saved machines follow when the user interface connects to them, see [In the
user interface](#in-the-user-interface). `update_check: false` turns this off too. Where `qcrew` cannot replace itself,
it only tells you of the new version.

It only updates what the installer has installed.

### Shell completion

`qcrew completion SHELL` prints a script that completes commands, options, fixed values, the names of sessions and saved
machines and, while the session runs, spaces, tabs, panes and agents. It never starts a server. Set it up once, then
start a new shell:

```sh
# bash, needs the bash-completion package
echo 'source <(qcrew completion bash)' >> ~/.bashrc
# zsh, after compinit
echo 'source <(qcrew completion zsh)' >> ~/.zshrc
# fish
qcrew completion fish > ~/.config/fish/completions/qcrew.fish
# elvish
echo 'eval (qcrew completion elvish | slurp)' >> ~/.config/elvish/rc.elv
```

```powershell
# PowerShell
Add-Content $PROFILE 'qcrew completion powershell | Out-String | Invoke-Expression'
```

## First steps

```sh
qcrew                 # open the session "default" and start it if it does not run
```

Press `ctrl+space` to search for everything in Crew, and type what you want: `split` finds `Split right`, and so do
its first letters `sr`. `enter` or a click does it, `esc` closes the list. A split opens a new terminal in a group of
its own, with its own row of tabs. `Files`, `Git` and `Overview` open in a [second sidebar](#second-sidebar). Then
pick `Detach`: the programs keep running, and `qcrew` shows them and your tabs again as you left them.

At the first start, `Show me around` in the welcome window points at the places of the screen one after the other:
the menu, spaces and agents, the tabs, `Overview`, `Files` and `Git`, all files and `Actions`, in the [narrow
view](#narrow-view) the switcher. `Take the tour` in the menu and in the list of actions starts it again. `Next` or
`enter` and `right` go on, `Back` or `left` go back, `Skip` or `esc` end it. While it runs, full screen is off and the
sidebar is open.

- Before you type, the list is short. `Here` holds what can be done with the active pane or tab, `Edit prompt` first
  in a pane with an agent, and `Always` holds `Go to`, `Snippets`, `All files`, `Settings`, `Keys` and `Detach`.
- Once you type, it finds every action, single settings, spaces, tabs, agents, [snippets](#snippets) and your own
  commands, each with its kind and the key you gave it. A setting opens at its place in `Settings`.
- `ctrl+b` opens the same list, as does `Actions` in the menu row, in the menu and in the switcher of the [narrow
  view](#narrow-view), and in Files, Git and Overview also `:`. Some systems keep `ctrl+space` for themselves: macOS can
  switch the input source with it, and VS Code can open its suggestions. Use `ctrl+b` there.
- `New agent` starts one of the agents found on the machine of the space: a click on it opens a terminal in the folder of
  the space or worktree and starts the agent there, in a new tab or with `new group beside` next to the active group.
  The one you started last comes first, and when the agent ends its shell stays. You find it in the list, in the menu of
  a space, in the window that asks for the name of a new tab, and with a right-click or a long press on `+`.
- All other keys go to the program in the focused pane. `ctrl+space` or `ctrl+b` pressed twice sends the second one
  there too.
- `All keys` shows the keys in effect, by where they work, [your own](#your-own-keys) among them.

With the mouse, the row of tabs of each group holds `+` and `Split`. The menu row over everything holds what is about
all of Crew: the menu under `Qatlas Crew`, `New space` and `Files` at the left, `Actions` and `⤢` for full screen at the
right. What can be clicked lights up under the pointer.

`Files` in the menu row opens a [window with all folders](#the-files-window) on all connected machines, whatever space
you are in. The view `Files` in the second sidebar stays with the project.

`Open the output in your editor` takes `$VISUAL`, `$EDITOR` or else `vi` (`notepad.exe` on Windows), in a tab of its own
in the same group. When you leave it, the tab before is shown again. In `Resize the group`, `h` `j` `k` `l` or the arrows
move a border, and `esc` or `×` leaves.

`Go to a space or pane` lists every space with its panes. Type to search by space, branch, folder, tab or
agent: all words must match, and a match of a space shows all its panes. `tab`, `shift+tab` and a click on a filter
narrow the list to one agent status. `up` and `down` choose a line, `enter` or a click goes there, `esc` closes. A
pane that ends while it is chosen leaves nothing chosen. Here as in every list and window the wheel scrolls and leaves
the chosen line; a key or button that would act on it out of view only brings it back.

`Clear the screen` empties screen and scrollback of a pane but the line with the cursor, so a half typed command stays.
The program gets no input, and nothing happens while it shows the alternate screen. The same is `Clear screen` in
the menu of a pane and `qcrew pane clear`.

### Navigate mode

`Navigate spaces and panes` in the list of actions starts it. The mode goes on until it is left, and no key reaches a
program while it runs. A badge at the lower left, in the narrow
view the rows below the terminal, names the space it is on.

| Key | Action |
|---|---|
| `up`, `down` | move to the space or worktree above, below, without showing it yet |
| `enter` | show it and leave |
| `1` to `9` | show the space or worktree of that row in the list and leave |
| `h` `j` `k` `l`, `left`, `right` | focus the group on that side, the mode goes on |
| `tab`, `shift+tab` | focus the next group, the previous one, and leave |
| `space` | with [other machines](#other-machines): collapse or expand the section of that space, its machine or `Pinned` |
| any other [key of yours](#your-own-keys) after the prefix | do that and leave |
| `ctrl+space`, `ctrl+b` | the list of actions; `esc` leads back, an action leaves |
| `esc` | leave |

The mouse works as well: a click on the name in the badge opens the list of spaces, a click on `×` or anywhere else
leaves.

### Text fields

The lines you type into and the editors of files, prompts and commit messages have the keys of desktop apps: `ctrl+a`
selects all, `ctrl+c` copies the selection and keeps it, `ctrl+x` cuts, `ctrl+v` pastes, `ctrl+z` undoes and `ctrl+y`
redoes. Shift with the arrows, `home` or `end` selects, as does dragging, and a double click selects a word. Without a
selection `ctrl+c` does nothing. In the editors `ctrl+f` searches. Filters of lists and the fields to search and replace
have the same keys.

In a line, `home` and `ctrl+e` go to the start and end, `alt+b` and `alt+f` a word back and forth, `ctrl+u` and `ctrl+k`
delete up to the cursor and from it, `ctrl+w` the word before it and `alt+d` the word after it.

If your terminal does not paste on `ctrl+v` itself, `qcrew` reads the clipboard of the machine it is started on with
`pbpaste`, `wl-paste`, `xclip` or `xsel`, on Windows directly. Where it cannot, as through SSH without a forwarded
display, it pastes what was last copied in `qcrew`.

### Copy mode

`h` `j` `k` `l` or arrows move, `w` `b` `e` by words (`W` `B` `E` by blank-separated words), `0` `$` `^` in the line,
`{` `}` by paragraphs, `g` `G` to the start and end, `ctrl+u` `ctrl+d` half a page, `ctrl+b` `ctrl+f` or PageUp and
PageDown a page. `v` or space starts a selection, `V` selects lines, `y` or `enter` copies and leaves. `/` and `?`
search, `n` and `N` repeat. Every match on the screen is marked, the current one is also bold and underlined, and
`3/12` counts it from the oldest match. From 10000 matches on, the total shows as `10000+`. `esc` drops the selection
and the search, then leaves, as `q` and `×` do.

`ctrl+space` and `ctrl+b` open the list of actions here too, and `esc` in it leads back. So `ctrl+b` pages up only if you
have set another prefix; PageUp always does.

### Your own keys

No action has a key until you give it one, in `Settings` under `Keys` or with `keys` in `config.yaml`. Only `ctrl+g`
opens [the prompt editor](#editing-the-prompt-of-an-agent) from the start, in a pane with an agent; `prompt_key`
changes it, and an action you give `ctrl+g` to takes it over. A key acts at once and needs `ctrl` or `alt`, or is `f1`
to `f12`. With `prefix+` any key will do: it acts as the first one in the list of actions, so press the prefix,
`ctrl+b` or `ctrl+space`, and then that key. Once something is typed there, all keys are text. An action takes one key
or a list, and `1..9` stands for the number keys. A symbol is written as the character it types. `prefix` sets another
key than `ctrl+b`; `ctrl+space` opens the list all the same, unless you give it to an action.

`Keys` in the settings lists the prefix, the prompt editor, every action and your commands with their keys. The search
there finds an action by its name or by a key, and `Press a key` shows what has the key you press.

- `Add key` records a key by pressing it. For an action you first choose whether it follows the prefix or acts on its
  own. While it records, every key counts as the new one, also `enter` and `ctrl+space`; `esc` cancels.
- A key that is in use names what has it and moves only if you say so, `Cancel` is chosen. The only prefix and the key
  of a command of yours cannot be moved.
- A click on a key removes it, `Reset` gives a row its default. `Reset all` does that for the prefix, the prompt editor
  and all actions after asking, keeps your commands and copies the file beside itself first.

A change holds at once and keeps the comments and other entries of the file.

```yaml
keys:
  prefix: ctrl+a                          # or a list
  new_tab: [prefix+c, ctrl+alt+t]
  zoom: prefix+z
  switch_tab: prefix+1..9
```

The actions are those of herdr where it has them: `help`, `settings`, `new_workspace`, `rename_workspace`,
`close_workspace`, `workspace_picker`, `goto`, `snippets`, `session`, `detach`, `reload_config`, `open_notification_target`,
`previous_workspace`, `next_workspace`, `previous_agent`, `next_agent`, `focus_agent`, `new_tab`, `new_agent`,
`rename_tab`, `previous_tab`, `next_tab`, `move_tab_previous`, `move_tab_next`, `switch_tab`, `switch_workspace`, `close_tab`,
`rename_pane`, `edit_scrollback`, `clear_pane`, `copy_mode`, `save_snippet`, `focus_pane_left` (`down`, `up`, `right`),
`last_pane`, `swap_pane_left` (and so on), `cycle_pane_next`, `cycle_pane_previous`, `split_vertical` (right),
`split_horizontal` (down), `split_left`, `split_up`, `close_pane`, `zoom`, `resize_mode`, `resize_pane_left` (and so
on), `toggle_sidebar`, `tour`, `fullscreen`, `full_width`, `cycle_area` (Overview, Files, Git), `toggle_second_sidebar`,
`transfers`, `doctor`, `leftovers`, `trash`.
`navigate_workspace_up`, `navigate_workspace_down`, `navigate_pane_left`, `navigate_pane_down`, `navigate_pane_up` and
`navigate_pane_right` are the keys of [navigate mode](#navigate-mode), which `workspace_picker` opens. They are plain keys
without `prefix+`, and not `esc`, `enter`, `tab`, the arrows left and right or a number, which have a fixed meaning there.
They alone have a default, and `""` switches one off.

A wrong, unknown or doubled entry is reported with its line, and all others apply.
`Reload config` applies what you have changed in the file.

### Your own commands

`commands` in `config.yaml` gives a key to a line of shell text. `key` and `command` are needed, the key follows the
rules above. `type` is `shell` (the default, runs in the background and only reports a failure), `pane` (a new pane
in a group beside that of the focused one) or `popup` (a window over the panes). A popup takes all keys and the mouse,
closes when its program ends or with `×`, and takes `width` and `height` as cells or as a share such as `"80%"`, half
the screen if not set. It also stands in the list of actions, under its `description` or else the command.

```yaml
commands:
  - key: prefix+alt+g
    command: lazygit
    type: popup
    description: Git
    width: "80%"
    height: "80%"
```

A command runs on the machine of the session, in the folder of the focused pane, with `/bin/sh -c` or `cmd.exe /c`.
`QCREW_ACTIVE_SPACE_ID`, `QCREW_ACTIVE_TAB_ID` and `QCREW_ACTIVE_PANE_ID` name where it was called. A background
command has no terminal to type into, and what it leaves running ends with it, at the latest with the server.

### Mouse

- What can be clicked lights up under the pointer, lighter in a dark theme and darker in a light one. Programs in
  panes and everything else stay as they are.
- A button explains itself in a tooltip when the pointer rests on it. One that shows its name shows only its key, in
  the accent color, and without a key a sentence about what it does. One with an icon alone shows its name first. A
  name cut short shows in full. A click, a key or the wheel closes it. Terminals and the narrow view have none.
  `tooltips: false` turns them off, also under `Appearance` in the settings.
- Dragging over text [selects it](#copying). It never presses what it starts or ends on. Only in the list of `Files` a
  drag that starts on a file or folder takes that along, see [Files](#files).
- Right-click or long-press a space, a tab or a pane for its menu. `esc` or a click beside it closes it.
- `Qatlas Crew` at the left of the menu row opens the menu: the settings, the keys, reading the settings again,
  [checking the setup](#if-something-is-wrong) and detaching. In little width the names in that row give way to their
  signs. Full screen, the narrow view and windows of less than 3 rows have no menu row.
- Closing a space asks first, and so does closing its last tab or pane. Closing any other tab or pane with `×`, a menu
  or a key asks while a program runs in it and names it; a shell that waits at its prompt closes at once, and `qcrew`
  also asks if it cannot tell. `confirm_close` changes this: `never` closes tabs, panes and spaces without a question,
  unless unsaved changes would be lost. Commands and scripts never ask. Tabs with `Overview`, `Files`, `Git`, a file or
  a diff end no program and ask only about unsaved changes. If something else closes such a tab, `qcrew` offers to open
  it again with changes that are kept nowhere else.
- If processes detached from the terminal and would go on after closing it, the question names them with their age and
  offers `End all and close` and `Close, keep running`. Known services such as tmux are marked and never ended this way.
  `close_ends_leftovers: true` ends the others without a question. On Windows closing a terminal ends all of them, known
  services included, so the question only says so. What closes without a question, such as a command, a script, a
  program that exits or a whole space, is told afterwards: a note leads to the list.
- `Leftover processes` in the menu, among the actions and in Doctor lists what terminals left behind on the machine you
  look at, with terminal, age, processor time and memory. `End` ends the chosen one, `End all` every one but known
  services.
- The sidebar has two tabs with their number of entries: `Spaces` and the `Agents` that run in them. Each list has
  the full height, and `qcrew` remembers the tab. The dot is the status: red needs you, yellow works, cyan is done and
  not yet looked at, a green circle is idle. It shows in terminals wider than 64 columns. Narrower ones get the
  [narrow view](#narrow-view).
- A space without a name of its own is called after the repository or folder of its first pane and follows it. A tab
  without one shows its position. Renaming a space or tab to nothing, also with `qcrew space rename w1 ""`, goes back
  to that.
- A space shows its branch, the number of changed files and the commits to push `↑` and pull `↓`. A folder that holds
  several repositories shows their number and the changed files in all of them.
- Click a space to show it, drag it to reorder, and click `▾` to fold its worktrees. Click an agent to go to its pane.
  Drag an agent of another space over a group to [show it there as well](#panes), with the same places as for a tab,
  see below. `Open beside` in the menu of an agent or a space puts it to the right of the active group.
  The wheel scrolls the list, `by space ▾` or `by urgency ▾` sorts the agents. The keys for spaces and agents choose
  their tab.
- `Pin to top` in the menu of a space keeps it above the others, marked with `★` and with its agents first in either
  order. Pinned spaces and the others are each dragged among themselves, and a worktree stays with its space. With
  [other machines](#other-machines) the pinned spaces of all of them stand under `Pinned`, and their order there is kept
  by the `qcrew` you sit at. Scripts use `qcrew space pin`, `unpin` and `move`.
- `New space` in the menu row opens a space: pick its folder in the list, or type to filter. `esc` or a click beside the
  list cancels. With several machines connected, `On machine` or `tab` chooses where. The space is named after the
  folder; with `prompt_new_workspace_name: true` it asks for the name first.
- Drag the edge of the sidebar to change its width, double-click it for the default. `« Collapse`, the whole last row,
  leaves a narrow strip, and `»` at its foot expands the sidebar again. `qcrew` remembers this for each session.
- `sidebar_width` is the width until you drag the edge, 26 columns by default. `sidebar_min_width` and
  `sidebar_max_width`, 18 and 36, bound it, a dragged width too. The sidebar never takes the whole terminal.
- `sidebar_start_collapsed: true` starts with the sidebar collapsed. Once you have collapsed or expanded it, your choice
  counts.
- `status_indicators: symbols` shows the status of agents as `×` needs you, `◐` works, `✓` done and `○` idle instead
  of dots, so that they differ without color too.
- Right-click or long-press `Spaces` or `Agents` and choose `Show both lists` for the spaces above the agents, or
  `Show as tabs` to go back; the settings file keeps it as `sidebar_content`. Drag the line between the lists, or
  double-click it for the default. A very low terminal has tabs anyway.
- `sidebar_when_hidden: gone` leaves nothing of a collapsed sidebar and puts `» Sidebar` at the left of the top row of
  tabs.
- Each group has its own row of tabs, and a click in a group makes it the active one. Click a tab to show it, drag it to
  reorder, with a mark at the new place, double-click it to rename it, click `×` on the current one to close it and `+`
  for a new one. The wheel over the tabs goes to the next one. Where the tabs do not fit, `‹` and `›` move the row and
  leave the shown tab as it is.
- Drag a tab over a group to see where it can go. Let go on `←`, `→`, `↑` or `↓` for a new group on that side, on
  `Add as tab` to put it into the group, or in a row of tabs for that place in the row. The room the tab would get is
  filled. Places that would change nothing do not show. `esc` or letting go anywhere else leaves everything as it was.
- A new tab, from `+` or the key, asks for its name with its number filled in: `enter` takes it, typing replaces it.
  `tab_ask_name: false` skips the question. `tab_close_sign` puts `×` on every tab or none, and `tab_min_width` sets the
  least width of a tab. The menu of a tab always has `Close`, and `Move right`, `left`, `up` and `down` put it into a
  new group beside its own, if that has other tabs.
- While no [second sidebar](#second-sidebar) shows, the icons of `Overview`, `Files` and `Git` are at the right of the
  top row of tabs, the one of `Git` with the number of changed files. A click opens the view there. `Overview` and `Git`
  need a repository in the folder.
- `Split` in the row of a group puts a new terminal to its right, left, above or below. The menu of a terminal
  offers the same.
- `Actions` opens a bar at the bottom with the most important keys, which you can click as well.
- `⤢` at the right of the menu row shows only the terminals and the status line. `⤢ Exit full screen` at its left end
  leads back; in the narrow view, a tap anywhere on the line but the mouse does.
- The status line under the window says how the folder of the active tab stands: branch, changed files and lines,
  commits to push and pull or `pushed`, and the folder. A folder with several repositories shows their number and how
  many have changes, commits to push and commits to pull. Click it for `Git`, or for the `Overview` with several
  repositories. At its left end a [mouse](#mouse) tells whether right-clicks in the terminal go to its program: it is
  violet then. At its right end are the [icons of the snippets](#snippets), `Edit prompt` for a pane with an agent, a
  globe while a [preview in the browser](#preview-in-the-browser) runs, and the version, or `Update VERSION → VERSION`
  to install a newer one. Where the line is narrow, the folder and the version give way first. `status_line: false`
  turns it off. The narrow view has none. Full screen always has the line, in the narrow view too.
- Click a pane to focus it. The upper border of the focused pane, if there is one, has a button to close it and,
  with more than one group, one to zoom its group.
- `Move to…` in the menu of a pane takes it to a new tab or a new space, and its program keeps running. A tab or
  space it leaves empty goes away. `Last group` goes back to the group used before, in any space. Scripts use
  `qcrew pane move`.
- Drag the line between groups to resize them: only the two at it change. Double-click it to give all groups of its
  row the same size again, see [Panes](#panes). The wheel and the scrollbar move through the output of a pane.
- Files and folders that exist show in the accent color where a terminal names them, also in programs that use the
  mouse, shortly after the output rests. On a background of the program's own that would be hard to read, they are
  underlined instead. Ctrl+click opens a file in a tab of the space, at the line that follows it as in `main.go:12`,
  and a folder in the Files window. Right-click a path for `Open`, `Show in Files`, which marks it in its folder, and
  `Copy path`. A path belongs to the machine of its pane. A click only shows a file and never starts anything.
- Ctrl+click opens a web link. Where no browser can be shown, for example through SSH, the address is copied.
  Hold Ctrl over a web link or a path to underline it; most terminals need a pointer movement to report the key. Links
  that programs mark, such as `ls --hyperlink`, open the same way. Those to web pages also reach your terminal, which
  can open and copy them itself. Those to files do not, since your terminal may run on another machine.
- Your terminal sees each click first, and some keep Ctrl+click for links they find themselves. The right-click works
  in all of them.
  - Windows Terminal opens web links itself and does not pass that click on. It does not look for paths, so Ctrl+click
    on one reaches `qcrew`.
  - VS Code opens web links and paths itself and passes the click on as well. There, and in other terminals built on
    xterm.js, `qcrew` leaves Ctrl+click on both to the terminal, so that nothing opens twice. VS Code looks for a path
    where its own window is at work, so for others use `Open` in the menu. On a Mac VS Code uses `cmd` for this, and a
    `qcrew` that runs on the Mac opens links and paths on Ctrl+click itself. Inside tmux `qcrew` may not notice VS Code.
- An older server finds no paths. Then only web links open, and links to files go to your terminal as they are.
- A program that uses the mouse gets these events itself, apart from Ctrl+click on a link or path and the right button.
  `Send right-clicks to pane` in the menu of a pane hands it that button too, for this pane only. The menu then opens
  on the frame of the pane, with a modifier key held, such as `ctrl`, or while the program does not use the mouse. The
  mouse at the left end of the status line says where right-clicks in the active terminal go, and a click on it
  switches that. `right_click_passthrough_modifier`, such as `alt` or `ctrl+alt`, names keys that send one right click
  to the program without them; `shift` cannot be used, and the default is none.
- `mouse_scroll_lines` is how many lines a step of the wheel moves the output of a pane, 3 by default.
- `mouse_capture: false` leaves the mouse to your terminal, except while the focused program asks for it. Menus, the
  sidebar, the second sidebar, the tab row, borders, the status line, Ctrl+click and the tabs with files, git and the
  overview then do not react, paths have no color, and the buttons for a new tab and those of the menu row are gone;
  `ctrl+space` finds what they do. Panes, messages and the narrow view still react while a program has the mouse.

### Panes

A space is divided into groups, each with its own tabs, and each tab shows one thing: a terminal, one file or a
[diff](#git). Tabs with [Files](#files), [Git](#git) or the [Overview](#overview), made by `qcrew tab open` or an
earlier version, keep working like any other. The commands call a group a `stack`. Groups that follow each other in one
direction form a row, side by side or one above the other. They are all the same size, also after you split or close
one. A split in the other direction counts as one group of the row. Once you have moved a line of a row, by mouse or
keys, your sizes stay: a split halves only its neighbor, and a closed group leaves its room to a neighbor. Double-click
a line of the row or pick `Even out the row` to make them equal again.

An agent of another space can show beside your own terminals: drag it from the sidebar, or pick `Open beside` in its
menu, or in the menu of a space for the terminal used last there. It gets a tab with the name of its space and its
status, and works there like any terminal. It stays in its space, and the sidebar lists it once. A line at the left edge
of the list marks the space, or worktree, it comes from. While its tab is active, the status line, `Overview`, `Files` and `Git` are about the folder of the agent. Closing the tab, in whatever
way, ends nothing, and `Go to agent` in its menu leads to the space of the agent. The tab goes when the program ends.
A program has one size, that of the place where you used it last; elsewhere it is cut off or leaves room free. Agents
of [another machine](#other-machines) cannot show beside.

`Zoom the group`, also `Zoom` in the menu of a terminal, shows the active group alone; `Unzoom` in the top row of tabs
or the same action brings the others back. Focus keys work meanwhile and show the other group alone.

The settings page has these under `Panes`. The panes are framed, and their programs sized, by the settings on the
machine of the session, so every client looking at a tab sees the same. A change holds for running programs at once.

- `pane_borders`: `off`, the default, draws no frames, `always` frames every pane.
- `pane_scrollbars: false` shows no scrollbar and gives programs its column.
- The upper border of a pane with an agent names the agent and its folder, unless the pane has a name of its own.
  `show_agent_labels_on_pane_borders: false` shows the title of the program there, as for other panes. This one is read
  by the client.

A pane without an upper border has no title and no buttons; split, zoom and close it from its menu, by right-click or
long-press. If you sent right-clicks to that pane, hold a modifier key to open the menu.

### Second sidebar

`Overview`, `Files` and `Git` show in a second sidebar, at first at the right and each as a tab of its own over the
whole height. The [prompt editor](#editing-the-prompt-of-an-agent) can be a view there too, `Prompt`. It has no icon in
the top row of tabs, no full width, and follows the active agent instead of a folder.

- An icon in the top row of tabs opens its view. While the sidebar shows, the three are only there: the open views as
  tabs, the one in front with its name and `×`, and the others as dimmed icons behind the tabs of the first group of the
  last column, in full width behind the tabs of the large view. A click on a tab or a dimmed icon brings its view to the
  front, `×` closes it. Without a view the sidebar is gone.
- `Collapse` at the bottom of the sidebar, or `toggle_second_sidebar`, hides it with all its views, and the tabs get the
  whole room. A click on one of the icons brings it back as it was, with that view in front, and so does every other way
  to a view. What a view holds stays.
- `⋯` at the right end of the row opens the options of the view, and so does a right-click or a long press on its tab.
  The menu only has what is possible and fits in the window:
  - `Move right`, `left`, `up` and `down` put the view into a group of its own on that side, with its own tabs, or move
    it past the group that is there. `Show as tabs` puts all views back together.
  - `Sidebar right`, `left`, `top` and `bottom` put the whole sidebar on that side of the terminals. The list of spaces
    and agents stays where it is. At the right and left the sidebar begins in the row of the tabs, which ends at it, and
    at the top it stands above that row. Where the row gets narrow, names of its buttons give way to their signs.
- Drag a tab of the sidebar for the same: over a group of views, let go on `←`, `→`, `↑` or `↓` for a group of its own
  on that side, on `Add as tab` to put it into the group, or in a row of tabs for that place in the row. Over the
  terminals, the tile at the closest edge puts the whole sidebar on that side. The room it would get is filled, and
  places that would change nothing or do not fit do not show. `esc` or letting go anywhere else leaves everything as it
  was, and so does a change of the window, the space or the open views meanwhile. A view in full width stays where it
  is. Views never go among the tabs of the space, nor those among the views.
- `Overview`, `Files` and `Git` are about the folder of the active tab: the space, the worktree, or the folder of an
  agent shown beside. Each folder keeps its own selection and search.
- `□` beside `⋯` shows these three in full width: over the whole space, with the tabs of all its groups in the row
  above. A click on one of them leads to it, with the view beside it again, as does anything else that brings up a tab,
  and `With terminal`. The other open views stay as tabs. The terminals behind the view keep their size. In a space a
  view opens again in the size in which it was closed there, and a space left with a view in full width shows it like
  that when you come back to the space. An agent or tab you go to there comes into sight instead.
- Drag the line between the sidebar and the terminals to change its size, double-click it for the default: about a third
  of the width, more with groups side by side, or two fifths of the height. It is at least 30 columns wide and leaves the
  terminals at least 40, or 6 rows high and leaves them 8. Above or below the terminals, and between groups one above the
  other, the line is the free part of the row of tabs.
- Drag a line between two groups of views to give one of them more room, double-click it to make the row or column equal
  again.
- Which views are open, where they are, the ones in front, all sizes and whether the sidebar is collapsed are
  remembered by the `qcrew` you sit at, for each session. Every client has its own.
- Where the window has no room for the groups, which need 24 columns or 5 rows each, their views show as tabs of one group
  until there is room again. Where there is none for the sidebar and the terminals, the view with the keyboard shows in
  place of the terminals, and `esc` leads back.
- `cycle_area` goes from the terminal through `Overview`, `Files` and `Git` and back. `focus_pane_right` in the rightmost
  group goes into a sidebar at the right, and the other `focus_pane` keys into one on their side. In the sidebar they go
  from group to group, and from the last one back to the terminal, as does `esc`, unless the view uses that itself.
  `full_width` shows a view in full width, and back. `close_tab` closes the view that has the keyboard. The `Here` part
  of the list of actions is about that view, and has `Edit prompt` for an agent in the active tab.
- A file opened from a view shows in a tab of the space, and so do [diffs and commits](#git) from `Git`. Unsaved work,
  such as a commit message you have begun, stays when its view closes.
- In little width the actions of a view lose their names and keep their signs.

### Narrow view

A terminal of up to 64 columns, such as a phone, shows one column that is worked by tapping. The terminal starts in the
first row, and a large button fills the two rows at the bottom, so that it stays above an on-screen keyboard.

- The button shows the space and tab, the number of agents that wait for you and that work, the branch and the number of
  changed files. Tap anywhere on it for the switcher, and again (`× Close`) to leave it. Taps there never reach a
  program.
- `Edit prompt` opens a line above that button. Its `Large` button gives the editor the whole screen, and `Line` there
  brings the line back.
- Only the active tab shows. The switcher has the tabs `Spaces` and `Agents`, and below the list the tabs of all groups,
  `Overview`, `Files`, `Git`, `All files`, `Edit prompt`, `Settings`, `+ new space` and menus with every other action.
  Swipe to scroll, tap to go there, long-press a space, an agent or a tab for its menu.
- `Overview`, `Files`, `Git` and an open file fill the screen. `‹ Terminal`, above the button, leads back, from a file
  `‹ Files` to the list.
- `All files` opens [the Files window](#the-files-window) with the machines, places, favorites and recent folders behind
  `Places ▾` and `Back to the space` at the top. Its tabs and folders stay when the terminal gets wider or narrower.
- In copy and resize mode the two bottom rows hold the buttons to move, select, copy and leave instead. Long-press a
  pane for its menu.
- On very narrow terminals long names are cut with `…`.

If your terminal is wider than 64 columns and you want this view, raise `narrow_width` (20 to 200) to at least its number
of columns. To find that number, open `Settings`: the entry `Widest narrow view` says how wide the terminal is. `tput cols`,
run before you attach, prints it too. Change the value there, or put a line such as `narrow_width: 80` in `config.yaml`.

### Snippets

`Snippets` shows the commands, prompts and scripts in `~/.qatlas/snippets/`, a folder that other Qatlas tools share, on
the machine you sit at. Your own are in `mine/`, one file for each. Other sources on the list of that folder, such as
those of a team, show beside them. Snippets from the older single file `~/.qatlas/snippets.yaml` are copied into `mine/`
by themselves, also those an older program adds there later, and that file stays as it is. Changes made in the folder do
not go back into it.

`Settings`, `Snippets` manages where the snippets come from, on the machine you sit at, also while a window shows
another one. `Connect repository` takes a private repository, empty or with snippets from another of your devices, and
`Sync now` transfers both ways. `Disconnect` keeps the snippets. Below are further sources, each with a switch, and `Add
repository`. `qatlas`, from `github.com/castrowithcee/qatlas-snippets`, is offered there and off until you turn it on. A
source that is off is not listed or searched. `qcrew` never writes to `qatlas`, also not for those who may: changes made
in its folder by other means are not sent, and until they are undone nothing new is fetched there. The git login of your machine is used. Where it does not suffice, `Give
access` offers a token, which stays on this device and works for every repository on that host it may open, or a deploy
key, which opens one repository and is added there by you. Errors stand in the settings with what to do, and your
snippets stay usable without a network. Crew syncs by itself: it gets what is new when it starts, sends what you save,
change or delete at once, and looks again every 15 minutes, after a failure in waits from 1 minute up to 2 hours. Only
connected sources that are on take part, and `Sync now` does it at once. While `qatlas` is off, the list of snippets
offers it, until you click `×`. In the settings, `up` or `down` move into these sources, `up` from the first button
leaves them again.

With a connected source, the status line shows how the transfer stands: `✓` all is well, `▲` a problem that passes,
such as no network, or changes that wait, `⊗` something for you to do, which a notification tells once. Its tooltip says
when it last synced and why not, and a click opens `Settings`, `Snippets`. `§` beside it opens the list. In little room
both icons give way to the branch and the changes.

Open it with `Snippets` in the list of actions, in the menu, the menu of a pane or the switcher of the narrow view. Your
own snippets come first, the last used on top and then by name, followed by those of each other source in the same way.
With several sources, each snippet names its own. Without a search a source that is not yours shows only the snippets
you have used, and a line says how many more a search finds. A search finds what you type as one piece of text in the
name, the text or a tag, whatever the capitals. Once you type, the list of actions finds them too, and inserts the one
you pick.

- With several sources, `Source` above the list offers `All`, `Mine` and each other one, and `qcrew` remembers your
  choice. A click on a tag shows the snippets with that tag, until you click its `×`. `backspace` in an empty search
  drops a filter too.
- Snippets for another system than that of the terminal, which is that of the server, are left out. A button such as
  `Linux ×` says so: click it to show all, and `○ Linux only` to filter again. Nothing is left out while `ssh` runs in
  the terminal or if the server does not name its system. The shell does not matter here, except for a file that names
  one with `shell:`: with `powershell` it is listed in PowerShell only, with `sh` everywhere else.
- `Insert` or `enter` puts the snippet into the pane that was focused when the window opened, and sends nothing.
  `Run` or `ctrl+enter` also presses enter there. While you [edit a prompt](#editing-the-prompt-of-an-agent), the list of
  actions puts it into that text at the cursor. A terminal that cannot tell `ctrl+enter` from `enter` inserts, so click
  `Run` there. `snippet_run: false` removes `Run` and its key.
- A snippet of a source that is not yours asks before its first `Run`, and again once it has changed. The question names
  the source and shows the whole line, with the stored text too where values were filled in. If it does not fit, it
  scrolls, and `Run` goes on to its end before it runs. Your own snippet with `confirm: true` asks every time.
- Each `{{name}}` asks for a value. A snippet with names opens one page with all of them, with the line it makes above:
  values stand out in it, an empty one still shows as `{{name}}`, and a long line scrolls with the wheel or `pageup` and
  `pagedown`. Each name has its comment, a field that starts with its default, and its choices to click, and any other
  value can be typed. `enter` goes to the next field and from the last one does what you opened the page with, `Insert` or
  `Run`. `ctrl+enter` runs. An empty value goes in as it is, in a command as an empty argument. What you type is not saved.
- In a command the values are quoted for the shell in front. Where `qcrew` cannot tell it, such as with `ssh` or an
  agent in front, a snippet offered on Windows alone is quoted for PowerShell and every other for `sh`. `cmd.exe`
  cannot take a value apart from the command, and `nu`, `elvish`, `xonsh`, `csh` and `tcsh` read quotes in another way,
  so such snippets are refused there. `fish` refuses a value with a backslash and a command with `\'`. A value with a
  line break stands in one line, in the quotes `$'...'` of `bash` and `zsh`, such as `$'a\012b'`. In a command of several
  lines so does every value with anything but letters, digits, `-` and `_`. `fish` and `dash` do not read these quotes,
  so such values are refused there, also in `sh` on Linux, which can be `dash`. Snippets with `{}`, which stands for
  chosen files, cannot be used here.
- A `{{name}}` of a command may stand in quotes, as in `"https://example.com/{{version}}/file"`, and the value is quoted
  for them. Where a shell could read a value as code, the snippet is refused and the window of `New` and `Edit` says what
  to change, such as quotes around the whole word, or single quotes around text with `!`, which a shell may take for its
  history.
- Every file in `scripts/` of a source, such as `mine/scripts/backup/db.sh`, is listed as a script, also without
  metadata. `Insert` and `Run` put in its call with the path of the file and its quoted arguments. The first line with
  `#!`, or else the ending, names the program that runs it.
- `{{script:backup/db.sh}}` in a command or text stands for the path of that script of the same source. If the script is
  missing, the list says `script not found`, and inserting the snippet opens its window, which offers the scripts there
  are. In a source you cannot write to, it only says that a script is missing.
- In a terminal on [another machine](#other-machines), `qcrew` first copies the script to
  `~/.qatlas/crew/cache/scripts/` there, where only you can read it, and puts in the call with that path. Only the
  scripts of the snippet you put in are copied, not other files they use. With `Run`, a script of others is copied only
  after you agreed to it. Once a script has changed, the next `Insert` or `Run` copies it again, and the copy of one that
  is running stays as it is. Copies that you have not put into a terminal for a week are removed. If the copying fails,
  or you type in the terminal or go elsewhere meanwhile, nothing is put in and `qcrew` says why. An older `qcrew` there
  has to be updated first.
- While `ssh` runs in the terminal, no script is put in, as `qcrew` does not know the machine behind it.
- The question before the first `Run` of a snippet of others also shows the whole text of each script it runs, and comes
  again once a script has changed.
- A command or text may have several lines. It goes in only if the program takes bracketed pastes. A snippet with
  `kind: text` is listed for every shell, and its values are put in as they are, without quotes.
- `New`, `Edit` and `Delete` change the file of one snippet and keep your comments and other keys. `Edit` on a snippet
  of `qatlas` or of another source you cannot write to saves a version of your own, which stands in for the original. `Delete` is offered
  only where you can write, and deleting your version brings the original back. A file that cannot be read is left out,
  the others stay, and the window says why. A folder of a newer format is never written.

`Save as snippet` in the menu of a pane, or in the list of actions, opens the window of `New` with the text you have
selected there, as a `Text` in a pane with an agent and as a `Command` elsewhere. Some programs take the mouse and
select by themselves. Without a selection in `qcrew` the window therefore takes the text that the program in the pane
copied last, as long as nothing else was copied since, and else, for a program that takes the mouse, the clipboard of
the machine you sit at. It says where the text is from, and warns at once if it looks like a password or token. Where
that clipboard cannot be read, such as through SSH without a forwarded display, the window has only what the program
copied, or stays empty and says so. `qcrew` then does not notice what you copied since in another application.

The window of `New` and `Edit` has these fields, each for the mouse and for `tab` and `enter`:

- `Name`, then `Source`, which is where the snippet is saved. Where you can write to several, choose one.
- `Kind`: `Command`, which a shell reads, `Text`, such as a prompt, or `Script`. A script cannot become a command or
  text later, nor the other way round.
- `Offered on`: `All`, or one or more of Linux, macOS and Windows. A new snippet starts with `All`.
- For a script, `File in your scripts folder`, such as `backup/db.sh`, its text, and `Arguments`, such as
  `{{database}} {{days}}`, whose names get rows like those of a command. A new file name in `qcrew` also changes the
  references to the script in the snippets of its source. A file renamed outside of it has to be chosen again. An
  existing script cannot be moved to another source. A file that is not UTF-8 text or is larger than 128 KiB cannot be
  edited here.
- The command or text. It grows to eight lines and then scrolls, `Large editor` makes window and field bigger, and
  `enter` starts a new line.
- Each `{{name}}` in it gets a row while you type, with a comment or example, a default and choices split by commas.
  What you wrote there stays until you save, even while the name is missing from the text.
- `Tags`: `enter` or a comma makes a chip, `×` or `backspace` in the empty field removes it, and the tags you already
  use are offered below. What is still typed counts when you save.

`ctrl+s` or `Save` saves, `esc` or `Cancel` closes and asks first if you have changed something. If the text looks like
it holds a password or token, `Save` warns once and then offers `Save anyway`.

### Editing the prompt of an agent

`Edit prompt` is the first entry of the list of actions in a pane with an agent. It also stands in the status line, or
in the top row of tabs without one, in the menu of the pane, in that of `Qatlas Crew` and in the switcher of the narrow
view. It opens a line with a full editor and Markdown colors at the bottom of the agent's terminal, or a larger window
in its room. The editor stays with its agent while you go to other tabs, spaces, machines and `Files`, and every agent
can have one of its own. A click into the agent gives it the keyboard, and a click into the editor takes it back. `✎` in
the sidebar marks an agent and its space or worktree while a prompt there has changes. `Cancel` or `esc` drops the text
and asks first if you have changed it. `Copy all` copies it. The editor has the [keys of desktop apps](#text-fields) and
starts at the end of the text. `ctrl+space` and `ctrl+b` open the list of actions over it, for a snippet. `Edit prompt`
gives the keyboard to an editor that is already open.

Behind an item of a Markdown list, `enter` starts the next one and goes on counting in a numbered list. On an empty item
it leads one level out, and ends the list on the outermost. `tab` indents an item and `shift+tab` takes it back.
Markdown files that you edit in `Files` do the same.

At first the editor is a line. It is one row high, grows with the wrapped text up to eight rows and then scrolls; the
program keeps its size, only less of it shows. Behind the last row are the buttons `Layout`, `Send` and `Close`, the
last like `esc`.

In every layout `enter` starts a new line, `Send` or `ctrl+enter` sends and `ctrl+s` applies without sending. Pasted
text is only inserted and never sent, also with line breaks.

In the larger layouts the actions of the editor are at the top of the window: undo, redo, search and `Copy all`, then
the layouts. `Cancel`, `Apply` or `Paste` and `Send` are at the lower right, with a blank row between them and the text.
Undo, redo, search and the layouts show only their icon. `qcrew` remembers the last layout you clicked, and the text and
the cursor stay while you change it:

- `Line`: the line described above.
- `Below`: under the last lines of the agent, a third of the height at first. Drag its upper line to make it higher or
  lower. The program keeps its size, only less of it shows.
- `Sidebar`: the view `Prompt` of the [second sidebar](#second-sidebar), which you move, resize and close like the
  others. The terminal keeps its size.
- `Free`: a window over the agent's terminal. Drag its upper line to move it and its lower right corner to resize it.
  It never leaves the terminal, and the program keeps its size.
- `Large`: the whole terminal of the agent.

`qcrew` keeps the dragged sizes and places for each agent until you quit it. With `Below` and `Free` the wheel over
the terminal scrolls its output while you go on writing, and you can select text there; the line does so too. A small
terminal leaves out what has no room. Where it is too small for the windows, and in the narrow view, there are
only `Line` and `Large`, and `Large` fills the screen while you use it.

`Prompt` shows the text of the agent in the active tab, and every agent keeps its own. Going to another agent leaves the
keyboard in the terminal. For an agent without a begun text the view shows a hint, and `ctrl+g` or a click there reads
its input field. `×` closes the view like `Cancel` and asks first if you have changed the text. After `Send` the view
stays open. Where the sidebar has no room, such as in the narrow view, a line in the terminal stands in, and `qcrew`
keeps your choice.

`Always open` on the settings page, `prompt_always_open` in `config.yaml`, keeps the line under every agent for good. It
is off at first.

- The line has the keyboard when you go to an agent, is empty again after sending and has no `Close`. It goes when its
  agent ends. A text you have begun stays, then and when you switch the setting off, and the line is one like any
  other.
- Agents show their lists for `/` and `@` in their own input only, not in the line.
- `esc` and `ctrl+c` without a selection always go to the agent, so you can interrupt it. While the line is empty it
  also gets `enter`, `tab`, the arrows, the page keys and every other key that writes, pastes or deletes nothing.
- The line keeps the keyboard when the agent asks something, so what you are typing never answers a question. It says so,
  and `ctrl+g` or a click into the agent gives the agent the keyboard until the question is answered. Menus of the
  agent also work from the empty line, with the arrows and `enter`.
- A click into the agent at any other time, or `Type in the agent` in the list of actions, gives it the keyboard until
  you press `ctrl+g`, use `Edit prompt` or come back from another agent.
- In the line, `ctrl+g` and `Edit prompt` change to the larger layout you chose last, `Below` at first, and back with
  your text. Closing or sending there leads back to the line as well.
- While the view `Prompt` shows, it takes the place of the line, also after sending, and the keyboard stays in the
  terminal when you go to an agent.
- The line reads the input of the agent only when you send or apply. If it holds a text you have not seen, that comes
  in front of yours and nothing is written yet: check it and send again. If it cannot be read, `qcrew` asks before it
  pastes your text behind it. Other agents than Claude Code and Codex get your text at their cursor. If the connection
  ended while it was sent, they may have it already, so `qcrew` asks before it pastes it again.
- The program has three rows less, also for other clients of the session, and keeps that size while the line grows. A
  terminal with less than eight rows gets no line.

With Claude Code and Codex the window holds the text of the input field, and `Apply` puts it back without sending it.
With every other agent the field cannot be read: the window starts empty, and `Paste` pastes your text at the cursor,
without removing what the field holds. If the program does not take pasted text as one block, text of more than one line
is not pasted; copy it instead. `ctrl+s` does the same as `Apply` or `Paste`.

`Send` or `ctrl+enter` does that too and then presses `enter`, so the agent gets the prompt. Where the window pastes,
whatever the field already holds is sent along. Many terminals report `ctrl+enter` as `enter`, which only starts a new
line; use the button there. Empty text is not sent. While the agent asks something, such as for a permission, nothing is
pasted or sent, and the text stays in the window. If the question only comes up after the text has reached the field,
the window says so and offers no `Send` any more: answer the question and send the field off in the agent.

- A block of pasted text opens in full if it was pasted through `qcrew` since the prompt was last sent, and if its
  length tells it apart. `qcrew` keeps such texts in memory only, never on disk. Otherwise, and with an image, the
  field is not read: delete the block and paste the text again, or write new text in the window and paste that.
- A line break of yours can look like one the agent made to fit its field. The window says in how many places it
  may have read one as something else.
- Codex does not say how many rows of a long prompt are out of view, so the window reads it row by row. It does not
  open if equal rows fill the whole input field, because they cannot be told apart, or if the field is only one row
  high.
- A `$name` or `@file` in a long prompt can open a list in Codex that is not drawn. While Codex works, the window then
  does not open, as closing a list that is not there would interrupt it.
- If writing fails, the window stays and names the file that keeps your text. If pasting fails, the window stays and
  holds it.
- Closing a pane, tab, worktree or space with a changed prompt asks first, whatever `confirm_close` says. So does
  switching a machine off.
- When a pane closes, by you, its program or another client, every changed text is saved to a file. A dialog names the
  files, and `Copy text` copies the texts. If only the agent ends, the window stays.
- The windows stay while a machine is not reached or the server here is replaced. When the client ends, it saves every
  changed text and names all the files. With `--remote`, where a lost connection ends the client, `qcrew` does not
  open a new server by itself after saving texts. These files are in `state/sessions/NAME/prompts/`.

`ctrl+g` opens it too, the key with which Claude Code, Codex and Gemini CLI open an editor themselves, and then also
applies the text. In a pane without an agent it goes to the program. `prompt_key` in `config.yaml` or on the settings
page sets another key, `""` none. `prompt_layout` says how the editor opens; without it, as a line.

### Integrations

An integration makes an agent report its session through a hook or a plugin, so that `qcrew` knows which conversation
runs in which pane. Those of Kimi Code, MastraCode, Pi, OMP, OpenCode and Kilo Code also report whether the agent
works, is blocked or is idle. `Settings`, `Integrations` connects agents to Crew this way, updates the connection and
disconnects them. It shows for each agent whether it was found on the machine and whether it is connected: connected,
connection out of date or not connected. Agents that were found come first. The command does the same with the same
words; to connect is `install` there, to disconnect `remove`:

```sh
qcrew integration list
qcrew integration install claude   # or another id of the list; also updates
qcrew integration remove codex
```

Nothing is installed by itself. Both ways first show the files they change and ask; without a terminal to ask in, the
command changes nothing unless `--yes` is given. The files are on the machine of the server:

| Id | Agent | Folder | Settings files | Hook script or plugin |
| --- | --- | --- | --- | --- |
| `claude` | Claude Code | `~/.claude` or `CLAUDE_CONFIG_DIR` | `settings.json` | `hooks/` |
| `codex` | Codex | `~/.codex` or `CODEX_HOME` | `hooks.json`, `config.toml` (switch `hooks` on) | the folder |
| `copilot` | GitHub Copilot CLI | `~/.copilot` or `COPILOT_HOME` | `settings.json` | `hooks/` |
| `devin` | Devin CLI | `devin` in `XDG_CONFIG_HOME`, `%APPDATA%` on Windows, else `~/.config` | `config.json` | the folder |
| `droid` | Droid | `~/.factory` | `settings.json` | `hooks/` |
| `qodercli` | Qoder CLI | `~/.qoder` or `QODER_CONFIG_DIR` | `settings.json` | `hooks/` |
| `qwen` | Qwen Code | `~/.qwen` or `QWEN_HOME` | `settings.json` | `hooks/` |
| `cursor` | Cursor Agent | `~/.cursor` or `CURSOR_CONFIG_DIR` | `hooks.json` | the folder |
| `agy` | Antigravity CLI | `~/.gemini/config` or `ANTIGRAVITY_CLI_CONFIG_DIR` | `hooks.json`, its block `qcrew` | `hooks/` |
| `grok` | Grok CLI | `~/.grok` or `GROK_HOME` | `hooks/qcrew.json` | `hooks/` |
| `kimi` | Kimi Code 0.14.0 or newer | `~/.kimi-code` or `KIMI_CODE_HOME` | `config.toml`, a marked block | `hooks/` |
| `mastracode` | MastraCode, the folder is made if missing | `~/.mastracode` | `hooks.json` | `hooks/` |
| `pi` | Pi | `~/.pi/agent` or `PI_CODING_AGENT_DIR` | none | `extensions/qcrew-agent-state.ts` |
| `omp` | OMP | `~/.omp/agent`, `PI_CONFIG_DIR` or `PI_CODING_AGENT_DIR` | none | `extensions/qcrew-omp-agent-state.ts` |
| `hermes` | Hermes Agent | `~/.hermes` or `HERMES_HOME`, `%LOCALAPPDATA%\hermes` on Windows | `config.yaml` | `plugins/qcrew-agent-state/` |
| `opencode` | OpenCode | `opencode` in `XDG_CONFIG_HOME`, else `~/.config`, or `OPENCODE_CONFIG_DIR` | `tui.jsonc`, `tui.json`, `cli.json` | `plugins/`, the folder, `qcrew-opencode/` |
| `kilo` | Kilo Code | `kilo` in `XDG_CONFIG_HOME`, else `~/.config` | none | `plugin/qcrew-agent-state.js` |
| `letta` | Letta Code, not on Windows | `~/.letta` | `settings.json` | `hooks/` |

A hook script is `qcrew-agent-state.sh`, on Windows `qcrew-agent-state.ps1`. Your own hooks and settings stay; only the
block `qcrew` of Antigravity is replaced and removed as a whole. A settings file is copied to `backups/` beside it
before it is changed, the last 10 copies are kept. Removing leaves the switch `hooks` in `config.toml` on, since other
hooks may need it. If a hook of Devin names no session, `qcrew` asks `devin list` for the newest one of the project.

A reported state of Kimi Code, MastraCode, Pi, OMP, OpenCode or Kilo Code decides the status of the pane, also over what
the screen shows, until the agent ends. MastraCode and OMP have no screen rules, so without their integration they
always count as idle. Pi and OMP also count as blocked while another extension says so with the event `herdr:blocked`.
OMP reads its folder like Pi: with `PI_CODING_AGENT_DIR` set both use the same one, and `qcrew` refuses to install OMP
there. Hermes reports its session only.

OpenCode gets a plugin for its server, which reports for `opencode run` and `--mini`, and one for its TUI, which reports
the session you picked and what it does. The TUI plugin is named in `tui.jsonc`, or stays where `tui.json` names it,
and in `cli.json` for OpenCode 2. `cli.json` is not made while OpenCode 2 still has to take over `tui.json` or
`kv.json`; install again after its first start. A state of another session than the picked one is dropped. A TUI report
that did not arrive is sent again. Comments and everything else in these files stay.

In `config.yaml` of Hermes, `qcrew-agent-state` is added to `plugins.enabled`, or to `plugins` where that is a list. A
file that cannot be changed without changing other settings is refused. The lines between the two markers of qcrew in
`config.toml` of Kimi Code are replaced and removed as a whole; a setting that has to move with them is refused.

Every pane has `QCREW_SESSION`, `QCREW_SPACE_ID`, `QCREW_TAB_ID`, `QCREW_PANE_ID` and `QCREW_BIN_PATH`, the `qcrew`
program of the session, which the hook runs.

### Installing agents

`Settings`, `Integrations` lists the agents that are missing on the machine of the server below those that were found.
`Install agent` shows the whole command, where it comes from and the machine, and runs it in a new tab only after you
agree. On another machine Cancel is chosen at first. The commands are the official ones of the vendors and are built
into `qcrew`; where a vendor names none for your system, the address of its guide is shown instead. Once the command
has ended, `qcrew` says whether the agent is there and offers to connect it. The command does the same:

```sh
qcrew agent installable
qcrew agent install claude   # shows the command and asks; --yes without a terminal
```

`qcrew` never installs or updates an agent by itself; updates are the agent's own job. A way that needs root says so,
and you type the password in the tab yourself. An agent that needs Node.js takes the one in `PATH` if it is new
enough, else the one that `qcrew` downloads after you agree; its programs then go into `~/.qatlas/crew/tools/npm/`.
That folder, that Node.js and the folders of the vendor installers are added to the end of `PATH` in the terminals of
`qcrew`, so that they never hide a program of the system. A shell whose start files set `PATH` anew gets them back only
if it is bash.

### Sentinel

Sentinel checks what an agent is about to run in Crew and refuses what would destroy work or read secrets, with a
reason that the agent reads. It can protect Claude Code, Codex, Qwen Code, Droid, Kimi Code, GitHub Copilot CLI, Cursor
Agent, Grok CLI, Devin CLI, Antigravity CLI, Gemini CLI, OpenCode, Pi, Hermes Agent and Amp. Kilo, OMP, Letta, MastraCode
and Qoder CLI are not protected, because the check does not support them. It is off until you switch it on in `Settings`,
`Sentinel` or with the command, and it needs Node 22 or newer.

```sh
qcrew sentinel status
qcrew sentinel download   # shows version, size, source and folder and asks; --yes without a terminal
qcrew sentinel on         # shows the files it changes and asks; --yes without a terminal
qcrew sentinel off
```

A Node 22 or newer in `PATH` is used first. Without one, `qcrew` can download a fixed version from nodejs.org, only
after you agree: with `Download Node` in the settings, when you switch Sentinel on there, with `qcrew sentinel
download`, or with the repair of `qcrew doctor`. The download is checked against a recorded checksum and kept in
`~/.qatlas/crew/tools/` for `qcrew` alone. It needs no administrator and changes neither `PATH`, shell files nor the
registry. On Linux it needs glibc, so it does not run on Alpine, where you install Node yourself. When an update of
`qcrew` brings a newer version, the earlier agreement covers it: the server replaces the downloaded one in the
background while Sentinel is on, and keeps the old one until the new one runs.

Switching on adds one hook to each of these agents that is on the machine, beside your own hooks and that of the
integration, and keeps a copy of each settings file it changes. OpenCode, Pi, Hermes Agent and Amp get a small plugin of
Sentinel instead, a file of its own beside that of the integration; restart an agent that is running so that it loads
it. Switching off removes them. An agent that has not made its settings folder yet gets no hook; start it once, then add
it with `Renew hook` in `Settings`, `Sentinel` or `qcrew sentinel on`. The switch and the files are those of the machine
of the server.

| Agent | File | What to know |
|---|---|---|
| Claude Code | `settings.json` | From version 2.1.332 on, also the shell commands that it runs itself when it loads a skill are checked. A refused one is left out, and the skill loads without its output. After an update from an older version, renew the hook. |
| Codex | `hooks.json` | Open `/hooks` in Codex and trust the hook, again after it changes. |
| Qwen Code | `settings.json` | |
| Droid | `settings.json`, or `hooks.json` where your `PreToolUse` hooks are | Runs no hooks in a folder until you trust it. |
| Kimi Code | `config.toml` | Runs the call if the hook crashes or times out. It has no switch against that. |
| GitHub Copilot CLI | `hooks/qcrew-sentinel.json` | Runs the call if the hook times out. It has no switch against that. Shown as `not confirmed` if `settings.json` says `disableAllHooks`. |
| Cursor Agent | `hooks.json` | Always `not confirmed`: some versions of `cursor-agent` were reported not to run the hooks of the user. Runs the call if the hook crashes or times out. |
| Grok CLI | `hooks/qcrew-sentinel.json` | `not confirmed` on Windows. Grok also runs the hooks of Claude Code and Cursor; those of Sentinel stay quiet there. |
| Devin CLI | `config.json` | Runs the call if the hook crashes or times out. It has no switch against that. |
| Antigravity CLI | `hooks.json` | Runs the call if the hook crashes or times out. It has no switch against that. |
| Gemini CLI | `settings.json` | Runs the call if the hook times out or ends with another exit code than 0 or 2. It has no switch against that. Has no [integration](#integrations), only this hook. |
| OpenCode | `plugins/qcrew-sentinel.js` | Always `not confirmed`: OpenCode 2 runs plugins in a background service, see below. OpenCode 1 needs 1.18.29 or newer. A refused call is reported as an error. |
| Pi | `extensions/qcrew-sentinel.ts` | |
| Hermes Agent | `plugins/qcrew-sentinel/`, switched on in `config.yaml` | |
| Amp | `~/.config/amp/plugins/qcrew-sentinel.ts` | Always `not confirmed`: it is not established that Amp shows its plugins the environment of the pane or holds a call when a plugin fails. It has no [integration](#integrations). On Windows, Amp runs in WSL only, so use `qcrew` there. |

OpenCode 2 shares one background service between all terminals, and the plugin sees the environment of the terminal
that started it. If that was outside of Crew, the calls of agents in Crew run **unchecked**. If it was in Crew, the calls
of OpenCode in other terminals are checked too. To have the check run in the pane, run
`opencode service set disabled true`, or start it with `opencode --standalone`.

Crew never gets around the trust Codex asks for. It reads whether Codex has noted any trust for the hook, but not
whether that still fits it, so it shows Codex as `not protected` or `not confirmed`, never as `protected`. Check `/hooks`.
The check works only in Crew: the same agent elsewhere runs as before. Rules that a repository brings can only make it
stricter. Once on, a call that cannot be checked is refused, for example without Node, except where the table says
otherwise; `qcrew sentinel off` or `Settings`, `Sentinel` switches it off, and `qcrew doctor` names what is wrong.

Sentinel is a guard rail against mistakes, not a security boundary:

- It does not see what a program, script or recipe does inside.
- Claude Code before 2.1.332 runs the shell commands of a skill without asking a hook, so they are not checked there.
- An agent could switch it off itself.

The check is [cc-safety-net](THIRD_PARTY_NOTICES.md), which comes with `qcrew`. Its logs, which hold commands, are in
`~/.qatlas/crew/sentinel/`, readable only by you.

#### Tests elsewhere

`Tests elsewhere` is a rule that refuses test commands such as `go test`, `cargo test`, `pytest`, `npm test`, `vitest`,
`dotnet test`, `make test` or `just test` and tells the agent what to do instead. It is off until you switch it on, and
works only while Sentinel is on. The hint it gives is yours to change, in up to 256 characters; an empty one brings back
the default, which points to Qatlas Argus. `qcrew` never calls `qargus` and does not need it.

```sh
qcrew sentinel rule crew-tests-elsewhere on
qcrew sentinel hint 'Tests run in CI: push the branch and read the checks.'
qcrew sentinel copy        # your own version of the rule, to add or remove commands
```

A rule reads the command an agent runs. Tests that a recipe or program starts, such as those behind `just test-fast`,
are not seen, and neither is a test program called by another path, such as `/opt/venv/bin/pytest`.

Your own rulebooks lie in `~/.qatlas/crew/sentinel/rules/NAME/rulebook.json`, in the format of cc-safety-net. They can
only refuse more. This one, `rules/rake-test/rulebook.json`, refuses `rake test`:

```json
{
  "rulebook_version": 2,
  "name": "rake-test",
  "version": "1",
  "allowed_commands": ["rake"],
  "rules": [
    {
      "name": "rake-test",
      "command": "rake",
      "match": {"command_path": ["test"]},
      "reason": "Run tests in CI instead.",
      "intent": "use_alternative"
    }
  ]
}
```

`Settings`, `Sentinel` and `qcrew sentinel status` list them, with the reason for one that is not valid. Switch one on
there or with `qcrew sentinel rule rake-test on`. A rulebook that stops being valid is left out; the others and the
built-in protection stay. `qcrew sentinel copy` writes a new folder and replaces nothing, and an update of `qcrew` does
not change it.

### Skill for agents

With the skill of `qcrew` an agent in a pane can open panes, run commands there, start other agents, give them work and
wait for the result. It stops when it does not run in a pane. Install it for the agents that the open skills CLI supports:

```sh
npx skills add castrowithcee/qatlas-crew --skill qcrew -g   # without -g for the current project
```

`qcrew skill` prints the copy that fits the installed version, without a server. For Claude Code:

```sh
mkdir -p ~/.claude/skills/qcrew && qcrew skill > ~/.claude/skills/qcrew/SKILL.md
```

For an agent without skills, add the text to its instructions. Its source is
[`skills/qcrew/SKILL.md`](skills/qcrew/SKILL.md).

### Agents from scripts

```sh
qcrew agent start reviewer --kind claude --pane w1:p2 -- --model opus
qcrew agent prompt reviewer 'Review the last commit' --wait --timeout 10m
qcrew agent read reviewer --lines 100
qcrew agent rename claude planner               # or --clear for no name
qcrew agent list                                # agents and their status
qcrew agent get claude
qcrew agent focus w1:p2
qcrew agent read claude --lines 100
qcrew agent send-keys claude esc
qcrew agent wait claude --until blocked --timeout 5m
qcrew agent explain --target claude --verbose   # why it has that status
```

The target of a command is the ID or short form of a pane with an agent, else the name of an agent, else the name of a
pane with one, else the id of the agent, if only one pane has it.

A name such as `reviewer` has lowercase letters, digits, `-` and `_`, starts with a letter, has at most 32 characters and
does not look like an ID or a short form. It is unique in the session and independent of the name of the pane. It stays
when the pane moves and when the server is replaced, and ends with the agent.

`agent start` types the command of an agent into a pane whose shell waits for a command, passes on what follows `--`, and
returns once the agent is ready for a prompt. It has 30 seconds, or `--timeout` up to 5 minutes, then the name is free
again. If the agent asks something first, such as whether to trust the folder, the command exits with 6: the agent has
its name and waits for your answer.

`agent prompt` pastes a text, from standard input without one, and sends it off. An agent at work gets it too. One that
asks something gets nothing, and the command exits with 6. Several lines need a program that accepts pasted text. With
`--wait` the agent has to begin its work within 5 seconds, or the command exits with 7. It then waits like `agent wait`,
with the same `--until`, `--timeout` and exit codes. If the agent was at work before, the end of that work counts too.

`agent wait` returns when the agent is `idle`, `done` (finished and not looked at yet) or `blocked`, at once if it is
already, also for a status that lasts only a moment. `--until` names other statuses and may be repeated. Without
`--timeout`, in milliseconds or such as `30s`, it waits without limit. It exits with 3 on a timeout and with 4 if the
agent ended. What `agent read` prints comes from the agent: treat it as untrusted.

`agent read --source` is `recent` (default), `recent-unwrapped`, `visible` or `detection`, the text the detection rules
look at. `agent explain` shows which of these rules decides: for a running agent with `--target`, without a server for a
screen from standard input or `--file`. `--json` prints it as JSON.

### Worktrees

A worktree is another checkout of a repository with its own branch, so several agents can work on it side by side. It
shows as a group below its space.

- The menu of a space with a repository has `New worktree...` and `Open worktree...`. The menu of a
  group has `Open`, `Close` (the folder stays) and `Delete worktree checkout...`. The list of actions has them too.
- A new worktree takes a new branch or a free one. Its folder follows the branch name until you change it.
- New tabs and panes in a group start in the worktree, and `Files` and `Git` opened there show it.
- Deleting always asks first and names what is lost and what still runs. The branch is kept.

The command line does the same, in a running session:

```sh
qcrew worktree list
qcrew worktree create --branch fix-login --base main --label login --focus
qcrew worktree open --branch fix-login      # or --path FOLDER
qcrew worktree remove --space gr_5          # the group, as list shows it
```

`list`, `create` and `open` take the repository of `--space` or of the folder `--cwd`, without both that of the space of
the pane, or else the space in view. Paths count from the folder you call them in. `create` checks an existing branch out
and creates a missing one at `--base`, without `--branch` under a new name. `remove` deletes the folder and never the
branch. Where changes would be lost or an agent or program still runs there, it names them, removes nothing and needs
`--force`. Ignored files are deleted with the folder either way. `--output json` prints JSON, and a failure exits with 1.

### Overview

The icon of `Overview` opens a view with the repositories in the folder of the space and the one
around it, and the agents running in the space. A click on an agent goes to its pane. Nothing is fetched, the values
come from the local repositories and are read only while the overview shows.

- Several repositories show as a list by folder, each group under its name and size, with linked worktrees below their
  repository. The actions above switch between `Cards` and `Table` (`v`), which is remembered, and `Refresh` (`r`) reads
  all again. The titles of the table's columns, `Sort` above the cards, or `s` sort it.
- The filter (`ctrl+f` or `/`, `esc` leaves it) matches name, folder, branch and language. The selection beside it, or
  `c`, keeps what has changes, commits to push or commits to pull; `Clear filter` (`x`) empties the filter.
- A click or `Enter` opens the page of a repository, `‹ Overview` or `esc` returns to the same place in the list. A right
  click, a long press or `m` opens a menu.
- The page shows the state, the languages, the commits of the last twelve weeks, the last commits, the linked worktrees
  and the agents. `Git` (`g`), `Files` (`f`), `Open as space` (`o`) and `Copy path` (`y`) above it go on from there. A
  space with one repository shows this page at once.

Lines of code and languages are those of the commit checked out. Blank and comment lines, prose, data such as JSON,
lockfiles, links and submodules do not count. They are counted in the background at low priority, one repository at a
time, and only new file contents are read again. `incomplete`, or `~` in the list, means that a partial clone lacks
contents, which are not fetched.

#### Large files

`qcrew` shows which files are too long in lines or characters, and which functions in lines or branches, uncommitted
changes included. A warning sign with their number stands in the status line and beside the repository in the list,
where `too large` keeps only those. Files puts it behind each such file, and the page of a repository lists the three
largest. A click on the sign or `Show all`, or `Large files` among the actions, opens the list.

`Copy list` copies the shown entries, or only the checked ones, as text with sizes and limits, to paste into a chat.
By itself `qcrew` sends it to an agent only with the [setting](#settings-and-data) `Tell the agent by itself`, which is
off at first. Then an agent that is done gets the files and functions in its folder that went over a limit, or grew
further beyond it, while it worked, each once until it grows again. Nothing is sent while several agents work in that
folder, while the agent asks something, while there is text in its input field or in a prompt editor, or to agents other
than Claude Code and Codex.

`Allow this size…` in the menu of an entry asks why and lets the file or function stay as large as it is now; it shows up
again when it grows. `Limits` opens the [settings](#settings-and-data) of the limits for the project.

Measuring runs in the background on the machine of the project, and only changed files are read again.

### Files

The icon of `Files` opens a view with the folder of the space, the one its first terminal is in,
or of the worktree.

- The list is a tree. A click on the arrow before a folder, a double-click, `→` or `Enter` opens the folder in place,
  and `←`, another click on the arrow or a double-click closes it. In a folder `←` goes to the folder itself. Open
  folders and the marked entry stay as they are while the list follows changes and while you are elsewhere.
- A `.zip`, `.tar`, `.tar.gz` or `.tgz` file opens in the tree like a folder, on your machine and on others, and says
  `read only`. You can open its files, copy entries and paths, and paste or download the copies elsewhere. To change
  something, `Unpack` it first. An archive inside an archive stays a file, and `Find` and `Disk usage` do not look
  inside. A damaged archive, one with a password or one too large says so. With an older server it stays a file.
- `..` at the top shows the folder above, also that of the space, up to the root of the file system: double-click it or
  press `Enter` on it. The folder you come from stays open. `Parent folder` (`u`) does the same, and `Back to space`
  (`b`) returns. The path at the top left leads back up too.
- The actions stand at the top right. Click a row to mark it, double-click a file or press `Enter` to open it in a tab
  of its own. The row above the list switches sorting, folders first, hidden entries, `.git` and columns. `.git`, the
  folder of a repository or the file of a worktree, is off at first and shows only while hidden entries do. Both
  switches are also on the settings page under `Files`, hold in every space and stay after a restart. At the right of a
  name stands its state in git, which colors the name too, also among the matches of `Filter`: `M` changed, `?` new, `S`
  staged, `!` conflict. A folder with changes in it has a dot, `•`, in the color of the most urgent one. What git
  ignores is only dimmed.
- `Find` (`ctrl+f`) searches names and `Find text` (`f`, under `More`) the lines of text files, both with the same
  fields below the search box: `In this folder` or `Whole machine`, `Names` or `Text in files`, and `Regex`. In names `*`
  stands for any characters and the pattern has to match the whole name, such as `*report*25*.pdf`. Without `*` a part of
  the name is enough. `Start in`, only with `In this folder`, holds the shown folder and takes any other one, which counts
  once you press `Enter` or leave the field. Text on the whole machine starts with `Enter`, as it takes long.
- Hits show while the search runs, in the background and with low priority, on the machine of the tab and with your
  rights. Above them stands how far it is, how many it found, a reached limit, the network drives left out and folders
  such as `node_modules` that it does not look into. Double-click a hit or press `Enter` to open it, a line of text at
  its line. Its menu also has `Show in its folder`. Any new input, `Esc`, `Stop` or leaving the search ends it. A search
  that is still running when you go to another tab starts again when you come back. Text of PDF files is not searched.
- With an older server, `Find` searches names below the shown folder and `Find text` the lines of the files, in a screen
  of its own with results only at the end. `Filter` (`/`) looks only through the folders you have opened.
- You can have many files open, each once per space or worktree: opening it again goes to its tab. Drag the tab beside an
  agent or another file. Files of the same name show their folder too, the tooltip of a tab the whole path. `●` marks
  unsaved changes. The tabs come back with the session, and one whose file is gone says so.
- A file opens to be read, with syntax colors. The text shows at once and the colors follow, also in the editor. Where a
  file of a known language stays without colors, wholly or in part, a note above the text says why. The status row below
  it searches the text and switches wrapping and line numbers. `Copy path` (`c`) and `Insert path` (`i`, into the
  terminal used last in the space) are at the top, the first also in the menu of the tab. [Drag to copy](#copying) from
  it or from the matches of `Find text`.
- PNG, JPEG, GIF and WebP pictures show in the tab, also those of another machine, told by their content and not by
  their name. The picture shows whole and never larger than it is, with format, size in pixels and size below, and it
  shows again when the file changes. It loads over a connection of its own with progress, so everything else goes on,
  and `Cancel` or `esc` ends it: `Load again` (`r`) starts it again. Pictures of up to 32 MiB and 40 million pixels
  show. A terminal that draws no images says what the file is, and `Preview in browser` shows it there. Pictures in an
  archive, and files that only sudo can read, do not show.
- Text files of up to 20 MiB open and can be edited, also on another machine, but have syntax colors only up to 5 MiB.
  Over 20 MiB only the size shows. A large file shows its progress while it loads or saves, and the rest of
  `qcrew` goes on meanwhile. `Stop` or `esc` ends it: loading can be started again with `Try again` (`r`), and when
  saving, the file stays as it was and your changes stay in the editor. Over 1 MiB, the search is only in the editor
  and `Fill values` is off. If the server there is too old, it opens files of up to 1 MiB, and `qcrew` offers to update
  it. Files in an archive also open up to 1 MiB.
- Markdown files (`.md`, `.markdown`) open formatted, with headings, lists and tables drawn and frontmatter as names and
  values, also in the editor: there only the block with the cursor shows its Markdown. `Source`, above the file, shows
  the text as it is and `Formatted` goes back. The menu of a file in the list opens it the other way. `qcrew` remembers
  the last choice. In the open file `Ctrl`+click a link: a web address goes to your browser, a path opens the file in a
  tab, on the machine of the Markdown file. Nothing else is opened or loaded. `Blame` and Markdown files over 256 KiB
  show the source.
- `Edit` (`e`), in the list or in the open file, opens the same tab and changes a text file in an editor with undo,
  search and replace and syntax colors. `Save` (`ctrl+s`) writes it and keeps its rights, line endings and character
  set. Click to place the cursor and drag to select, or use the [keys of desktop apps](#text-fields).
- `Generate`, above the editor and in the menu of its text, makes a password, a hex or Base64 value or a UUID and puts
  it at the cursor or in place of the selection. Choose a common length or type one from 8 to 1024, the characters of a
  password or the random bytes of hex and Base64. Special characters are off at first, and `$`, `#`, quotes and spaces
  never occur. `Another` makes a new value and `Copy` puts it on the clipboard. `qcrew` remembers the kind and length,
  never a value.
- `Fill values` shows above an env or Compose file that has empty values or placeholders such as `changeme`. It lists
  each with its line, marks the names that look like a password or key, and lets you change kind and length of each.
  `Fill` writes the marked ones in one step, one undo takes them all back, and only `Save` writes the file.
- To generate into a terminal, search `Generate a password or key` in the list of actions. The value goes into the
  input of the terminal used last and is never sent. In front of an agent the window warns that the agent and its
  provider can read the value once you send it.
- If the file changed on disk, `qcrew` says so and never overwrites it on its own. Compare the two (`ctrl+t`), overwrite
  (`ctrl+o`), load the file (`ctrl+r`), or keep editing.
- Unsaved text is kept as a draft, also when you leave or close the tab or detach, and offered again when you edit the
  file, whose tab says that there is one. Leaving the editor or closing the tab with changes asks first. A file has one
  editor at a time: `Edit` in another tab of the same file goes to it.
- If you rename, move or delete a file that is open, its tab stays with the old name and says that the file is no longer
  there. Unsaved text is kept, `Create again` (`ctrl+n`) writes it under that name.
- `New` (`n`, folder `N`), or `More` (`m`), a right-click or a long press on an entry, create a file or folder, edit,
  move, rename (`f2`) or delete (`delete`). A new entry goes into the marked folder, or beside the marked file.
- `Delete` puts what is marked or selected into the trash of the machine it lies on, without a question. It is the
  trash of the system, so other programs show it too. If no trash takes an entry, as on some file systems, `qcrew` names
  the reason and asks before it deletes the entry for good. If the server there is too old for the trash, deleting
  always asks and is for good. The API methods `files.remove` and `files.remove.many` delete for good.
- `Trash`, in the menus of the list and in the list of actions, shows what the trash of the machine holds, with the
  place and the time of each entry. `Restore` (`Enter`) puts the chosen one back exactly there. If another file has the
  name by now, a file comes back beside it with a number in its name. If a folder is involved or the folder it was in is
  gone, it says so. It never replaces anything. `Delete for good` (`delete`) and `Empty` (`ctrl+e`) ask first.
  `Empty` takes only what the list has shown.
- After creating, renaming, deleting, moving or copying within a machine, a hint offers `Undo`, and `ctrl+z` in the list
  takes back one change after the other, also on another machine. What has changed since stays as it is, and `qcrew`
  names it; a copied or moved folder then stays as a whole. A file that was replaced does not come back, which the hint
  says too. New files, folders and copies go into the trash, and without one `qcrew` asks before it deletes them. Undo
  ends with the connection, and is missing if the server there is too old. It does not cover what was copied from
  another machine or deleted for good.
- `Select` (`x`), `space` or `ctrl`+click select several entries, also of several open folders. Then `Move`,
  `Cut` (`ctrl+x`), `Copy` (`ctrl+c`), `Copy paths` and `Delete` (`delete`) work on all of them, and `Done` or `esc`
  ends it. What a selected folder holds goes with it. Closing a folder with selected entries, going to another one with
  `..`, filtering or switching hidden entries also ends it.
- `Rename` (`f2`) with several entries selected opens one line for each name, in the order of the list, and renames
  all of them at once (`ctrl+s`). Two entries may swap their names, and a name may change only in case. All names are
  checked first: a wrong number of lines, or a name that is not usable, used twice or taken, is named and nothing is
  renamed. Nothing is replaced. If renaming stops halfway, `qcrew` names every entry that did not get its name,
  also one left with an interim name. `Undo` takes all names back together, or none if one of the entries has changed
  since. Names that a line cannot hold, such as with a line break, are renamed one at a time. If the server there is
  too old, `qcrew` offers to update it.
- `Permissions`, in the menu of an entry or of a selection, changes owner, group and who may read, write and run it, on
  machines with Linux or macOS. For a folder the last one is the right to open it. Type the rights as three digits such
  as `755`, or click the boxes. A click into the owner or group field lists the accounts of the machine of the files,
  typing filters them, and names or numbers that are not listed work too. Where several entries differ, `▣` and the
  empty field stay as they are, and only what you choose is written. `Also everything inside` takes in what the folders
  hold. Everything there then stays as it is until you choose it, and files keep who may run them. The progress shows
  with `Stop`, which leaves what is changed already. Setuid, setgid and the sticky bit are never changed. Links are left
  out and not followed. There is no `Undo`, and what could not be changed is named. If your rights are not enough,
  `qcrew` asks for [`sudo`](#files-that-need-sudo). If the server there is too old, `qcrew` offers to update it.
- On machines with Windows, `Permissions` shows and changes the owner, the attributes `Read-only`, `Hidden` and `System`,
  and the access list. Each entry of the list allows or denies an account `Read`, `Modify` or `Full`. `Special` is any
  other set of rights and stays until you choose a level. A line below an entry says so if it is for a part of a folder
  only. Entries marked `inherited` come from the folder above and change only there. Add a user or group by name or SID.
  A click into the owner or `User or group` field lists the users and local groups of that machine, as far as it tells.
  Without `Inherit from the folder above`, what came from there stays as entries of its own. Of several entries the
  window shows what all of their lists have, and what you add, remove or switch goes to all of them. What lies in a folder
  and inherits from it follows at once, and `Also everything inside` changes all of it in the same way, with progress
  and `Stop`. A link or junction is changed itself, and none is followed. An entry that has changed since the window
  opened stays as it is. If your rights are not enough, `qcrew` says so and leaves the entry as it is. There is no
  `Undo`.
- `Copy` (`ctrl+c`) takes the selected entries, or else the marked one, folders with all they hold, and `Paste here`
  (`ctrl+v`) puts them into the marked folder, or beside the marked file. That works on the same and
  on [another machine](#copying-files-between-machines). The paths are on your clipboard too, for use elsewhere.
  A copy beside its original gets a number, and if another name is taken, `qcrew` asks first. Within a machine its
  server copies by itself, so nothing of the files goes over the network, and owner, rights and times are kept as far as
  your rights allow. The progress shows under [`Transfers`](#copying-files-between-machines). If you stop or disconnect,
  the copying ends and leaves no half file. If the server there is too old, the files go through the `qcrew` you use, and
  there is no `Undo`.
- `Cut` (`ctrl+x`) takes entries as `Copy` does, and `Paste here` then moves them, to any folder of the same machine. The
  same question comes first if a name is taken, and `Undo` brings them back. Pasted on another machine, or on another
  drive of Windows, they are only copied and the originals stay.
- Drag a file or folder of the list onto a folder in it, or onto `..`, to move it there, and one of several selected
  entries to take all of them along. What letting go does stands next to the pointer, such as `Move notes.txt to docs`,
  or why it does nothing, as for a folder over itself or something in it. The folder that takes them is highlighted.
  `esc`, or letting go anywhere else, leaves everything as it is. The wheel scrolls the list meanwhile. If a name is
  taken, `qcrew` asks first, and `Undo` brings them back. The [narrow view](#narrow-view) has no dragging.
- A drag takes an entry along only if it starts on the row of one, and a click that slips to the next cell is none. The
  text of an open file and of the matches of `Find text` is [selected by dragging](#copying) as before. To get the name
  of an entry as text use `Copy path`, or select it with your terminal, most of which do that while `shift` is held.
- In a space on another machine, `Upload` brings files from the machine `qcrew` runs on into the marked folder, or beside
  the marked file. `Download` puts the selected entries, or else the marked one, there. See
  [Upload and download](#upload-and-download). `Download as ZIP`, in the menu, packs them into one zip file on the way
  there. That archive lies in a private folder of the other machine and is removed afterwards, also when you stop.
- `Pack`, in the menu and above a selection, makes a `.zip` or `.tar.gz` archive of the entries, which have to share a
  folder, in that folder. `Unpack`, in the menu of a `.zip`, `.tar`, `.tar.gz` or `.tgz` file, puts its content into a
  new folder beside it. A name that is taken gets a number, nothing is replaced. Both run on the machine of the files,
  show under [`Transfers`](#copying-files-between-machines) with `Stop`, and go on there if you disconnect. What stayed
  out is listed with the reason. Neither uses `sudo`.
- Files and folders that you drag from your desktop onto the list are copied into the marked folder, or beside the marked
  file, on this or another machine. `qcrew` cannot tell a drop from a paste, so it always asks first.
  The files have to be on the machine `qcrew` runs on. If they are not, it says so: start `qcrew` on the computer you sit
  at and [add the other machine](#other-machines) there. Paths dropped on a text field stay text, and a terminal gets
  them as before.
- To move, open the target folder in the list that appears and press `Move here` (`h`). `qcrew` asks before it replaces
  anything, and names every entry that could not be moved or deleted.
  If the folder is on another file system, such as a second disk or a USB drive, the entries are copied there first, with
  the progress under [`Transfers`](#copying-files-between-machines). Each original is removed only once its copy is
  complete and on the disk, and a folder stays as a whole if something in it cannot be copied. What changes meanwhile
  stays too. `Try again` goes on with what is missing, and `Undo` brings everything back. Rights that the other file
  system does not know are lost, and rights that
  follow from the folder, as on Windows, are those of the new one. On another machine nothing of it goes over the network.
- `Compare with...`, in the menu of an entry, compares a folder with a folder or a file with a file, on this or another
  machine, the same path being offered first. With two entries selected it compares these two, also from above the
  selection. The result shows in `Files` with the sizes of both sides and filters for `changes`, `different` (`≠`),
  `only left` (`←`), `only right` (`→`) and `same` (`=`); `?` marks what cannot be read, which never counts as the
  same. Files of the same size and time count as the same without their content being read, once both machines have
  said that they can read them. Those of the same size with other times are compared by their content. A click or
  `Enter` on a changed file shows its diff in the tab for diffs, unless it is too large or not text. `Stop` ends the
  comparison, `Refresh` repeats it, and `Back` or `esc` returns to the list. Comparing only reads and never uses
  `sudo`.
- `Preview in browser`, in the menu of a file and over the open one, shows an HTML, SVG or PDF file or a picture
  [in your browser](#preview-in-the-browser), `Safe preview` in the menu does so without scripts and Internet.
- `Disk usage`, in the menu of a folder or of the list and among the actions, shows what takes the room in the marked
  folder, or else in the shown one, the largest first, each with a bar. A click on a folder goes into it, `Up` (`u`) back
  up, `Refresh` (`r`) counts anew and `Back` (`esc`) returns to the list. The machine of the folder counts, only when you
  ask: the sizes grow while it does, and leaving the view stops it. Two folders can be counted at a time. It stays on
  the file system of the folder and follows no links. A folder that cannot be read says so, and sizes with `≥` are only
  the least.
  On Windows the sizes are those of the files, not the room they take on disk. It needs a server with a newer version,
  else `qcrew` offers the update, and it does not use `sudo`.
- List and files follow changes on their own.
- A file that belongs to someone else shows its owner in the list and in the editor.
- `esc` steps back and at last goes to the terminal used last.

#### The Files window

`Files` in the menu row, or `All files` in the list of actions, shows the folders and files of all connected machines over
the whole workspace, apart from any space. It starts in your home folder. The window belongs to the `qcrew` you use: no
space changes with it, and other clients do not see it.

- Each tab has its own machine and folder and stays with that machine, whichever one the workspace shows. All it does
  goes there. `+` opens another tab with the same folder, `×` closes one. The status line names machine and folder.
- `Two panes`, at the end of the row of tabs, shows a second folder beside the first one. Each pane has its own tabs,
  machine, folder, path and searches. A click or `f6` gives a pane the keyboard, which the accent of its tab shows, and
  the sidebar and the status line are about that one. Drag the line between them, a double-click makes them equal.
  `One pane` puts all tabs into one row again, with unsaved text as it is. If there is not enough room for two, only the
  pane with the keyboard shows, and `Other pane` or `f6` goes to the other one. Closing the last tab of a pane closes it.
  With an older server, a search or a count of `Disk usage` in one pane ends that of the other one on the same machine.
- `Cut` or `Copy` in one pane and `Paste here` in the other [move or copy](#files) files between them, also between
  [machines](#copying-files-between-machines), which only copies. Or [drag them](#files) into the other pane, onto a folder
  there or anywhere else for the folder it shows: that moves within a machine, and copies to another machine or drive of
  Windows.
- A double-click or `Enter` on a file opens it in a tab beside its folder, or goes to the tab where it is open. It reads,
  edits and saves as in a space, with `Generate`, `Fill values`, `Blame`, the preview and `sudo`. `esc` goes back to the
  folder and leaves the file open. A place chosen in the sidebar shows in the tab of the folder, not over the file.
- `●` marks a file with unsaved changes. They stay when you close the window or its connection breaks off, and a draft of
  them is kept on the machine of the file. Closing the tab asks first. Where no draft can be kept, as for a file that
  only `sudo` can read, `qcrew` asks before the text is lost, also if the session ends. If the machine was removed,
  `Copy text` puts it on the clipboard.
- A file is edited in one tab at a time: `Edit` goes to the tab of the window or space that has it in the editor. If the
  file was changed elsewhere, saving asks as [in a space](#files).
- The diffs of `Compare with...` show in a tab of the window.
- A double-click or `Enter` goes into a folder, the arrow before it opens it in place, and `..` or `Parent folder` (`u`)
  leads up, to the root of the file system or on Windows to the list of drives.
- Above the list are back (`alt+left`), forward (`alt+right`), the folder above (`alt+up`) and the path, every part of
  which a click opens. A long path loses parts in front. Each tab has its own history.
- The pencil or `ctrl+l` turns the path into a field for an absolute path, one that starts with `~`, or a Windows drive.
  It suggests what the machine of the tab has there, and `Tab` completes, `Enter` goes there and `Esc` cancels. The path
  of a file opens its folder with the file marked. A path that is not there is named up to the first part that is
  missing.
- The sidebar shows `Machines`, `Places`, `Favorites` and `Recent` in place of spaces and agents. A machine opens with your home
  folder there, and one that is not connected says why: a click signs in or connects it. `Places` are those of the
  machine of the tab: `Home`, `Downloads` if there is such a folder, `Whole disk` and `Trash`. `Recent` holds the last 8
  folders of all machines, without the places.
- `Favorites` are folders and files of all machines, the same list as in Qatlas Files. `Add to favorites` and
  `Remove from favorites` in the context menu of an entry change it, also in the view `Files` of a space. A favorite
  of another machine names it. Its host counts as a machine of `qcrew` if the name is the target of that machine or
  `ssh -G` gives both the same user, host and port. A dimmed one is on a machine `qcrew` does not know, and a click
  opens `Add machine` with it. A file favorite opens its folder with the file marked. Changes by other programs show
  within a few seconds. A file that cannot be read stays as it is, and the list says so.
- `Back to` with the name of the space, `Files` again, or going to a space or an agent, as with `Go to`, leads back. A
  line below it says how many agents wait for you, and a click on it shows their list. The window keeps its tabs and panes
  meanwhile, also after you detach and start `qcrew` again.
- What the view `Files` does with entries works here too: create, rename, move, copy, delete, `Undo`, `Permissions`,
  archives, `Compare with...`, transfers between machines and [`sudo`](#files-that-need-sudo), which you open for each
  machine on its own. What needs a space or a terminal is missing: `Insert path`, `Show commit` in `Blame`, and an
  external editor, so `Edit` always opens the editor of `qcrew`.
- `Preview in browser` serves the folder of the file and nothing above it, also within a git repository. A file at the
  top of a disk has no preview, as its page could read the whole disk.
- If the connection to a machine breaks off, its tabs say so and go on in the same folder or file once it is back.
- In the [narrow view](#narrow-view) `All files` in the switcher opens the window. It shows one pane at a time
  there.

#### Preview in the browser

The page shows with its styles, pictures and scripts, also from another machine, and loads again when one of its files
changes. The git repository around the file is served, or else the folder of the file, so links with `../` work. From the
[Files window](#the-files-window) it is always the folder alone. Hidden files and those below hidden folders are never
served; a file in a hidden folder shows with its own folder only.

- `Preview in browser` lets a page run its scripts and reach the Internet. Such a page can read every file that is
  served and send it elsewhere, so use it for your own pages. `Safe preview` stops both, for pages you do not trust.
- If `qcrew` runs on the machine you sit at, the browser opens and no port has to be forwarded, whatever machine the file
  is on. Where no browser can be reached, as through SSH, a window shows the address and the line `LocalForward` for
  `~/.ssh/config` on your computer. An address works once, `Copy address` gives a new one each time.
- Each window of `qcrew` has one preview. Another folder or the other view replaces it. It ends with `Stop preview`, which
  is also in the list of actions, and when you detach. If the connection to the machine of the file breaks off, the page
  stays as it is.
- While a preview runs, the status line shows a globe, also in the Files window and in full screen. Its tooltip names the
  file and the machine, and a click on it offers `Stop preview`. In the narrow view, full screen only shows the globe;
  stop the preview from the list of actions there.
- `preview_port` (settings, `Files`) is the port on the machine `qcrew` runs on. `0`, the default, takes a free one, or
  8765 where no browser can be reached. A port that is taken is reported, and no other one is used.
- Files that your rights are not enough for are not shown. A preview never uses `sudo`.

#### Files that need sudo

On Linux and macOS, when your rights are not enough to open, save, create, rename, move, copy or delete a file or
folder or to change its permissions, `Files` asks for your `sudo` password (or only for your consent, where `sudo` needs
none). Your own rights are always tried first, and `sudo` runs only the SFTP service of the system, never `qcrew` or an
editor, so `$EDITOR` is never started with `sudo` for such a file. The password is not stored or logged.

- An action with several entries asks once at most: what you may do yourself is done, and the rest goes on with `sudo`.
  If you cancel, the rest stays as it is and `qcrew` names it.
- A folder that only root may read says so in the list. `Use sudo`, at the top, reads it. Refreshing the list never asks
  for the password: once `sudo` has ended, the folder shows as it was read last until you press `Use sudo` again.
- `Delete` with `sudo` uses the trash of root. `Trash` lists it while `sudo` is open, each entry marked `Trash of root`,
  with `Restore` and `Delete for good`. `Empty` takes what the list shows, and its question says how much of that is of
  root. Root has a trash only where the way to it belongs to root alone. Elsewhere `qcrew` says so and asks before it
  deletes for good.
- `Undo` also takes back what was done with `sudo`, and asks for the password again if `sudo` is no longer open.
- `sudo_keep` (settings, `Files`) says how long it stays open: `once`, `5m` (default), `15m` or `connection`. While it
  is open, `Files` and the open files say so, and `End sudo` ends it at once. It also ends when you disconnect. The
  tab of such a file then keeps what it shows, or after a restart asks nothing by itself: `Use sudo` (`u`) reads the
  file again.
- It holds only for the window you typed the password in. Commands, scripts and agents never get it.
- What still runs with `sudo` stops when `sudo` ends, also with the time of `sudo_keep`. `once` is for one action with
  all its questions, for one minute at most. What was not done is named, and you can start it again.
- With `sudo` nothing outside of the folder is changed and no link is followed. But a link that someone puts in the way at
  that very moment is not seen. So before `sudo` changes anything, `qcrew` asks if others may write in a folder on the
  way, names the folder and says why. The start and the destination count, and all folders inside one that is copied,
  deleted or changed with what it holds. An action asks once for all its folders, before it changes anything, and each
  folder is asked about once while `sudo` is open. `Cancel` is chosen at first and leaves everything as it is.
- Others may write in a folder that belongs neither to you nor to root, that everyone may write in, or that a group may
  write in to which someone else than you and root belongs. In one with the sticky bit, like `/tmp`, only the owner of
  the entry counts. If the members of a group are not certain, `qcrew` asks: always on macOS, and on Linux where accounts
  also come from a directory such as LDAP. Access control lists are not seen, so it does not ask about a folder that
  others may write in only through such a list. `sudo_ask_shared: false` (settings, `Files`) turns the question off.
- Text that only `sudo` can read is never kept as a draft, so unsaved changes of it are lost when `qcrew` closes.
- Saving keeps owner, group and rights. It is refused if access control lists or extended attributes would be lost,
  or if you may not enter the folder of the file.
- Copying to or from another machine, packing, previews, `Compare with...` and `Disk usage` never use `sudo`. Windows has
  none. If the server on a machine is too old, only opening, saving and changing permissions use it there.

### Git

The icon of `Git` opens a view with the repositories in the folder of the space and the one
around it. The head names the repository, its branch and where it stands against the upstream; a click on the name, or
`r`, picks another one. Above are the actions of the view; in little width they show as signs, and what has no room is
under `More`. `‹ Changes` or `esc` leads back from the other views, which are also on the keys `1` to `4`. `m`, a right
click or a long press opens the menu of a row.

- A click on a change or commit, or `enter`, shows its diff in a tab of the space, named like the file or commit. The
  next one uses the same tab again, wherever you have moved it; a worktree has one of its own. The keyboard stays in the
  list, so the arrows go on through the changes or commits, and the tab follows. Click into the diff, or press `esc` in
  the list, to go to it.
  - After a restart, and in every client that has chosen nothing in `Git`, the tab says so. Every client sees its own
    choice there.
  - In full width the diff stands beside the list, without a tab. It shows in the view itself, with a way back to the
    list, in the [narrow view](#narrow-view), where there is no room for the terminals beside the view, and with a server
    of an earlier version. A `Git` tab made by `qcrew tab open` or an earlier version shows it beside or after its list.
- `Changes` lists what is not committed. In a diff, `n` and `p` go to the next and previous change, `v` puts the two
  sides beside each other or below each other. `ctrl+f` or `Find` narrows the list to the paths that hold what you type,
  `esc` shows all again.
  - Stage or unstage a file with `space` in the list or `Stage` above the diff, everything with `a` and `u`. In the
    diff, click a line or drag over the line numbers and signs (a click on a `@@` head takes the whole hunk) and press
    `Stage lines`, or move with the arrows, mark with `space` and press `s`; `S` stages the hunk. A drag over the text
    selects it for [copying](#copying), side by side only within the half where it began.
  - `Discard` (`delete` or `d`) gives up what is not staged, after asking. The file as it was goes to the
    [trash](#files) of its machine, and a hint offers `Undo`. Undo replaces the file only if it has not changed since. If no
    trash takes the file, nothing changes and `qcrew` names the reason. A server too old for that keeps a copy in its
    state folder instead. Such copies are removed at a start 30 days later.
  - `Commit` (`c`) opens the message. `Commit` below it, `ctrl+enter` or `ctrl+s` commits, `Cancel` or `esc` keeps the
    message for later and `Discard message` (`ctrl+d`) drops it. `Amend last commit` (`C`) changes the last commit; one
    that is already on a remote needs a second yes, since there is no force push. Git cannot ask for input here: a
    signing key has to be unlocked. The message has the [keys of desktop apps](#text-fields).
  - `Push` and `Pull` show while there is something to move.
- `History` lists the commits. `Enter` or a click shows one with its message, files and diffs. `History of this file` in
  the menu of a file shows only the commits that change it, `All files` (`esc`) shows all of them again.
- `Branches` lists local and remote branches, `*` marks the current one, `↑` and `↓` count the commits ahead of and
  behind the upstream. `Enter` or `Show history` opens the history of the branch.
  - `Compare`, or `Compare with …` in the menu of a branch, compares it with the current one, see below.
  - `Switch` (`s`) checks a branch out, a remote one with a local branch that follows it. `New branch` (`n`) starts one
    at the current commit. A switch that would overwrite changes is refused and changes nothing.
  - `Fetch` (`f`), `Pull` (`p`) and `Push` (`P`) show what Git says and can be cancelled (`Cancel` or `c`). There is no
    force push. Git and ssh cannot ask for input here: load keys with `ssh-add` or set up a credential helper.
- `Compare` shows what differs between two states: the files with their added and removed lines and the diff of the
  selected one. It opens in the tab for diffs, or in place of the view with a way back, and offers no staging or
  discarding, since it shows committed states.
  - In `History`, `Compare` asks for two commits one after the other. In the menu of a commit, `Compare with now`
    compares it with the checked out commit, not the working tree, and `Compare with another...` asks for the second.
  - Between branches it first shows only what the other branch changed since both split, as a merge would bring it.
    `Full difference` shows everything that differs, `Since common base` goes back. A line names which applies, and
    says so if there is no common base or the clone is shallow.
  - `Swap sides` turns old and new around. The view stays with the commits it started from, also if a branch moves or
    is deleted. `Compare` is missing with a server of an earlier version.
- `Stashes` lists the stash. `Stash changes` (`z`, with new files `Z`) saves the changes, `Apply` (`a`) and `Pop` (`p`)
  bring them back, `Drop` (`delete` or `d`) deletes an entry after asking.
- `Blame` shows who changed each line of a file last. It is above an open file, in the menu of a file in `Files` and
  `Git` and in the list of actions. Before each line stand the commit, its date and its author, once for the lines of
  one commit in a row, in little width only the commit. Lines that are not committed say `not yet`.
  - A click on a commit shows it in the tab for diffs. A right click or a long press on a line offers `Show commit`,
    `Before this commit` and `Copy hash`.
  - `Before this commit` shows the file as it was before that commit, under its name of then. `Newer version` or `esc`
    leads back, and `Hide blame` or `esc` to the text alone.
  - The text shows at once and the commits follow, `Stop` or `esc` ends loading them. Blame covers the first 20000
    lines. With a server of an earlier version there is no `Blame`, the list of actions offers the update.

`Clone repository` clones into a new folder and opens it as a space. It is in the window of `New space`, in the menu of
`Files` and in the list of actions. It asks for the address, the machine, the folder, which must exist, and the name,
which follows the address until you change it.

- The address is `https://`, `ssh://` or `user@host:path`, without a password. Git on the chosen machine logs in as it
  is set up there; Crew stores no credentials. If the login fails, the window shows what Git said and offers
  `Open terminal` on that machine and `Try again`.
- The clone runs in the background and goes on if you disconnect; the space opens when it is done. The status line
  shows how far it is. A click there, or `Clones` in the list of actions, cancels it or shows why it failed. A running
  clone shows there again after you reconnect, unless the server of the machine is of an earlier version.
- A folder that is there is never replaced, and a clone that fails or is cancelled is removed. If that is not possible,
  Crew says where it is. Submodules are not cloned, and a clone is stopped after two hours.
- A machine with an older server cannot be chosen and offers the update.

### Copying

Drag to select text in a pane, in an open file, in the matches of `Find text`, in the diffs, the commits and the output
of [Git](#git) and in windows such as `Keys`, `What's new` and questions. Letting go copies what is selected then, even
if a program changed it meanwhile. A drag beyond the top or bottom scrolls on. Line numbers, frames, the `+` and `-` of a
diff and the heads of its hunks are never copied, and a line that only wraps is copied as one.

Double-click a word to copy it, except where a double-click does something else, as on a match or on a line that can
be staged. In a pane, hold the second click and drag to take whole words.

In a pane the text stays marked after it was copied, until you click elsewhere or press a key, which reaches the
program. Its menu can [save it as a snippet](#snippets).

`Put in a terminal`, in the menu of the pane once text is selected there, and in the list of actions under `Here`, puts
a command where you can read and send it. It is never sent. `qcrew` takes a terminal of the space whose shell waits at
its prompt, preferably one in the same folder, the pane itself first, else it opens a new tab in the folder of the pane,
and shows that terminal. A terminal where a program or an agent runs, or where `qcrew` cannot tell, gets nothing.
On a machine with Windows it always opens a new tab, and puts the text in once the prompt shows there.
Control characters are removed, and on a single line so are line breaks at its end and a leading `$ `. Several lines go
in only if the shell takes bracketed pastes, otherwise `qcrew` says why not. As with a snippet, a program that selects
by itself can be used too: the text it copied last counts, as long as nothing else was copied since. Where your own
machine runs Windows, `qcrew` does not look at the clipboard for that, so it is always the text the program copied last.
A `qcrew` on the machine of the terminal that is older has to be updated first.

With `copy_on_select: false` letting go copies nothing, and `ctrl+c` (or `cmd+c`) copies the selection. Any other key
drops it, and in a pane it reaches the program.

Whenever text is copied, a short hint says so for two seconds. `notify_copied` and `notify_copied_position` in the
[settings](#settings-and-data) turn it off or move it. It cannot tell whether your terminal accepted the text.

`qcrew` copies with the OSC 52 sequence, which also works through SSH, and passes on what programs copy this way.
Your terminal has to support it. Inside tmux, set `set -g set-clipboard on`. On your own machine `qcrew` also copies
without it: directly on Windows, elsewhere with `pbcopy`, `wl-copy`, `xclip` or `xsel`.

### Images

Programs in panes can show images with the Kitty graphics protocol. `qcrew` draws them in your terminal with whichever
of these it supports:

- Kitty graphics: kitty and Ghostty.
- iTerm2 inline images: iTerm2, WezTerm and mintty.
- Sixel: terminals that report it, such as foot, Windows Terminal, xterm with Sixel enabled and tmux built with Sixel.

In any other terminal the place of an image stays empty. Images that a program puts behind its text are left out.

A program may send an image in its output or name a file, a temporary file or a POSIX shared memory object on the
machine of the server. Only regular files with an absolute path are read, up to 64 MiB. A temporary file is removed
after that, and is read only if it lies in a temporary folder and its path contains `tty-graphics-protocol`. On Windows
the path has to start with a drive letter, and there is no shared memory.

Images are on. `terminal_images: false`, or `Images of programs` on the settings page, turns them off for panes opened
after that: programs there are told that there are no images. A running pane keeps what it has until another server
takes it over.

## Sessions

A session is a background server with programs and their terminals. It does not depend on the terminal it was started
from: the programs go on when the window closes, the terminal app quits or an SSH connection breaks.

```sh
qcrew session attach        # open the session "default", start it if it does not run
qcrew session attach work   # the same for a session called "work"
qcrew session list          # all sessions: running, stopped or interrupted; --output json for scripts
qcrew status                # versions of qcrew and of the server, and whether it needs a restart
qcrew session restart work  # replace the server, the programs go on
qcrew session stop work     # end the session with all its programs
qcrew session delete work   # remove the files of a stopped session
```

**Session** in the menu, in the search of the actions and in the switcher of the narrow view does the same without a
terminal: it lists the sessions of this machine with their state, marks the current one and offers `Switch`, `New`,
`Restart`, `Stop` and `Delete`. It is missing with `--remote`.

- `Switch` and `New` leave the current session, which keeps running, and open the other one. Unsaved work holds this up
  as it does `Detach`.
- `Restart` replaces the server, the programs go on.
- `Stop` first names the programs of the panes that end, agents among them, and `Cancel` is chosen. If something has
  started meanwhile it asks again, and if the programs cannot be read it says so. A popup or a command in the
  background ends too. After stopping the current session you choose another one, start it again or leave Crew.
- `Delete` is there for sessions that do not run, and asks first.

- **Start:** the first `attach` starts the server. It gets the environment of that call, runs in your home directory and
  must answer within 15 seconds. Otherwise the error names the log file.
- **Environment:** new panes get `DISPLAY` and `WAYLAND_DISPLAY` as the client that attached last has them. On Linux
  and macOS, `SSH_AUTH_SOCK` of panes and of the git that `qcrew` runs is a fixed path per session that leads to the SSH
  agent of that client, so programs that run already reach it too. A client without an agent leaves the one before as
  long as it answers. Windows has one fixed SSH agent service.
- **Detach:** a client detaches when its connection ends, for whatever reason. Nothing in the session ends with it.
- **Crash and update:** a second small process holds the programs, so they go on when the server crashes or is replaced
  by `qcrew update` or `qcrew session restart`. After a crash the session is listed as interrupted, and the next
  `attach` brings it back.
- **Split tabs:** a session saved with several panes in one tab gets a tab for each of them in the same group, and
  their programs go on.
- **Older server:** opening a session replaces its server if that is of an older release than `qcrew`, without a
  question, and says so for a moment. For a session on [another machine](#other-machines) the `qcrew` installed there
  counts. Every program in a pane goes on. A newer server always stays, and so does one whose version cannot be compared,
  such as a development build. The switch waits up to ten seconds for a git action like a push or commit. If that still
  runs, or a popup or a command in the background would end, the session opens with the server it has and tells why. A
  server older than v0.3 stays too, as it cannot tell whether something would end, and `qcrew` names the command that
  replaces it. Commands that control a session and scripts never replace a server.
- **Open windows:** when the server is replaced, by whatever way, the other windows of the session open it again by
  themselves, with the `qcrew` that is installed then. Unsaved text in Files is kept as a draft before. A window with text
  that is nowhere else, such as a commit message or a prompt you are writing, stays as it is and only connects again.
- **Missing folder:** if the folder of a pane is not there when its session is restored, such as a drive not yet
  mounted, the pane keeps its folder and command and says so. `enter`, a click on `Try again` or `qcrew pane retry`
  starts it once the folder is back. The same works for every program that could not start.
- **Restart of the machine:** the programs end with it, also with `qcrew session stop`. The next `attach` brings back
  spaces, tabs and panes, each with a shell in its folder:
  - A program with a full screen of its own, such as an editor, that was last in front runs again in that shell, whether
    you typed it or opened the pane with it. When it ends, the shell stays.
  - Any other command a pane was opened with is typed into the shell but not sent off. Scripts never run by themselves,
    `enter` runs them.
  - A pane with an agent that has told its session through an [integration](#integrations) continues that
    conversation: the command of the agent, such as `claude --resume ID` or `codex resume ID`, is typed and sent off.
    Arguments the agent was started with are not repeated, and no saved contents are shown, the agent shows its history
    itself. Of two panes with the same conversation only the first continues it. When the agent ends or fails, the
    shell stays. `resume_agents: false` or `Resume agents` on the settings page leaves the shell only, and
    `resume_agents_delay_ms` is the pause between two agents, 100 by default.
  - Anything else, such as a script you typed, is gone. A pane whose agent has told no session gets the shell only, and
    an agent that had ended before the restart is not started.

  In doubt nothing runs. A program that something else has started, as `git log` starts its pager, does not count, nor
  one in a pipe or beside other programs of its job, nor what only shows other programs, such as `ssh`, `sudo`, `docker`
  or `tmux`. Variables given with `--env` are not saved, so in such a pane a program or agent is only typed. A command with line
  breaks or control characters, longer than 1000 bytes or that the shell cannot take safely is not typed at all.
  `restart_programs: false` in the [settings](#settings-and-data), or `Start programs again` on the settings page, only
  types full screen programs too.
- **Contents after a restart:** with `save_contents: true` in the [settings](#settings-and-data), or
  `Save what panes show` on the settings page, each pane also shows its last screen and scrollback above the new shell:
  text with its colors, without images and links. Behind a full screen program it is the screen the program was started
  from. After a crash, the output of about the last ten seconds can be missing. On Windows the shell starts on an empty
  screen, and what was there before is in the scrollback.

  > **This writes secrets to the disk.** Everything a pane shows is saved: passwords, tokens and keys that were printed,
  > even by accident, and what agents have read. That is why it is off by default. The files are readable only by you but
  > not encrypted, and backups of your home folder contain them. Turning it off deletes all of them.
- **Stop:** `qcrew session stop` returns when all programs and the server have ended. On Linux and macOS, `SIGTERM` to the
  server does the same.

In a pane of `qcrew`, `qcrew` and `qcrew session attach` do not open a session and say so. All other commands work there,
and so does opening a session on another machine through SSH. `allow_nested: true` in the
[settings](#settings-and-data) lifts this.

Scripts drive a running session with `qcrew space`, `tab`, `pane`, `terminal` and `events`; `qcrew help` lists them.
`qcrew pane split` opens a pane in a new group beside that of another one and answers with its ID. `pane focus
--direction`, `swap`, `resize`, `even` and `zoom` act on the group of a pane, and `pane move --tab` puts the tab of a
pane behind another one, with `--direction` into a new group beside it, or with `--space` into another space; the tab
keeps its ID and name. `qcrew stack` works on the groups themselves. `qcrew pane neighbor`, `edges` and `processes` tell
which pane is in the group beside, on which sides the group reaches the edge of the space and which programs run in a
pane. `pane zoom --mode on` or `off` sets the zoom, and `pane read --colors` keeps colors and styles.
`qcrew leftover list` shows the processes that detached from their terminal and those that closed terminals left behind,
with their command line, age, processor time, memory and id; `qcrew doctor` counts them and what they use. Both only read
and end nothing. `qcrew leftover end ID...` ends processes of that list, and `--all` every one but known services (tmux,
screen, `ssh-agent`, `gpg-agent` and an inner `qcrew`), with `--pane` only those of a pane. Each is asked to end and then
killed; a process id of the system is refused. The setting `close_ends_leftovers`, off by default and also under `Tabs`
in the settings, does this for what a closing terminal leaves behind. Missing are processes that cleared their environment, programs that macOS protects, programs that cannot be
read on Linux, such as `ssh-agent`, and on Windows those started through WMI. On Windows closing a terminal ends its
processes, so only detached ones of open terminals show there.
`qcrew events wait --event pane.exited --pane w1:p2` waits for one event, and with `--agent-status` for an agent.
`qcrew space get`, `tab get`, `pane get` and `pane current` show one of what the `list` commands show, and
`qcrew space move-block w3 w4 --before w1` moves several spaces together. `qcrew pane input --right-click pane` hands the
right button to the program of a pane, like the entry in its menu.
`qcrew pane clear-agent-authority` and `release-agent` forget what an integration reported about an agent.
`qcrew layout export w1 > layout.json` saves the groups, tabs, names, directories and start commands of a space or one
tab, and `qcrew layout apply --new-space --file layout.json` builds them again. Without `--new-space` the tabs of the
first group join the active group of a space and the others get groups beside it, and `--tab` replaces one tab and ends
its program. A pane without a command starts the default shell. A layout of format 1, whose tabs are split into panes,
can still be applied: each of these panes gets a group.

Scripts can say things about a pane or a space of their own, for instance
`qcrew pane report-metadata --source ci --title "deploy" --token build=passed --ttl-ms 60000`. A reported title shows on
the frame of the pane, with `pane_borders: always`, and `--display-agent` replaces the name of the agent there and in the
sidebar; state labels and tokens show in `get`, `list` and the events, as do those of `qcrew space report-metadata`.
Values are cut to 80 characters without control characters, and a report with `--seq` is dropped if it is not newer than
the last one of its source.

`qcrew terminal attach w1:p2` shows the terminal of one pane in your own and types into it. The pane has the size of your
terminal until you detach with `ctrl+b q`; `ctrl+b ctrl+b` types `ctrl+b`, and `--takeover` replaces another client that
has it. `qcrew terminal session observe w1:p2` prints the screen as JSON lines, `terminal.frame` with escape sequences in
base64 and `terminal.closed` at the end, and changes nothing. `terminal session control` does the same, gives the pane
the size of `--cols` and `--rows` and reads `terminal.input`, `terminal.resize`, `terminal.scroll`, `terminal.mouse` and
`terminal.release` as JSON lines from stdin. `qcrew terminal title set TITLE` names the window of your terminal until
`terminal title clear`.

`qcrew status` shows the version and protocol of `qcrew` and of the server of the session, where its socket is and
whether a restart is needed; `status client` and `status server` show one side. It never starts a server and exits with
0 also when none runs. `--session` picks the session and `--output json` prints JSON.

A name has at most 64 letters, digits, `.`, `_` and `-`. On Windows, device names such as `con` and a dot at the end are
not allowed.

Each session writes a log to `logs/NAME.log`, at most 1 MiB plus one older file. It holds events and crashes of the
server, but no terminal contents, commands or environments.

## If something is wrong

```sh
qcrew doctor                 # check everything, then ask once before repairing
qcrew doctor --confirm       # repair without a question
qcrew doctor --output json   # the findings for scripts
```

`qcrew doctor` checks the versions of `qcrew` and of the servers of your sessions, `config.yaml`, the rights and free
space of the [data folder](#settings-and-data), what your terminal can do, `git`, `ssh`, the installed
[integrations](#integrations), [Sentinel](#sentinel) and the saved [machines](#other-machines), with their
[key exchange](#other-machines). Each finding says what is wrong and what to do next, and what cannot be determined is
shown as `unknown`, in the other formats as `unchecked`.
The report names the ID of everything there is to mend, and `qcrew doctor ID` limits the run to it.

At a terminal it can then replace older servers, whose programs go on, update outdated integrations and set the rights
in the data folder. It lists these repairs and asks once. Without a terminal it only reports. It repairs nothing on
other machines. It ends with status 3 if an error remains.

`Doctor` in the menu and among the actions does the same in a window, always for the machine that the interface runs on.
It lists what `Fix` would do and changes nothing before you press it, then it checks again. `Copy report` copies all
findings. If the server of the session you are in is replaced, the session opens again.

## Interface

Programs can drive a session through the same protocol as the interface of `qcrew`. Its schema lists the methods with
their arguments and results, the events, the error codes, the allowed values and the layout of the messages. It is the
file [`api/qcrew-api.schema.json`](api/qcrew-api.schema.json), and every release carries it, listed in the signed
`checksums.txt`.

```sh
qcrew api                          # the methods with their JSON Schemas
qcrew api schema                   # a summary of the schema of this build
qcrew api schema --json            # the whole schema
qcrew api schema --file api.json   # the same, written to a file
qcrew api snapshot                 # the current state of the session, read only
```

`schema_version` goes up with every change that is not compatible: something is gone, has another type or becomes a
required argument. Additions keep the number, so accept fields, events and values that you do not know. A method with
`protocol_only` is one that no command of `qcrew` uses. Screens and images travel in binary frames that the schema does
not describe.

## Other machines

`qcrew` opens sessions on other machines with Linux, macOS or Windows through the `ssh` you have installed. Your keys,
agent and `~/.ssh/config` apply, or for a machine another config file, and `qcrew` never stores or sees credentials. On
Windows the OpenSSH server can use `cmd.exe` or PowerShell.

```sh
qcrew --remote dev@example.com                  # open the session "default" there, without saving the machine
qcrew --remote dev@example.com --session work   # the same for the session "work"
qcrew machine add dev@example.com --name build  # start qcrew there and save the machine
qcrew machine add build --ssh-config ~/work.ssh # the same, with another ssh config file
qcrew machine list                              # the saved machines, --json for scripts
qcrew machine status                            # check them without asking for anything, --json for scripts
qcrew machine reconnect build                   # log in here in the terminal and check the machine
qcrew machine rename build --name office
qcrew machine disable office                    # or enable
qcrew machine remove office                     # its sessions keep running
```

The target is what `ssh` takes: `host`, `user@host` or `ssh://user@host:port`. Up to 64 machines are saved in
`state/machines.json`, each with a name, the target, a session and whether it is on. `add` in a terminal offers the
sessions that run on the target, `--session` names one.

**Another config file:** `--ssh-config PATH`, with `add` and `--remote`, or `Other file` below the list of names. The
machine keeps the absolute path, and every connection to it runs `ssh -F PATH`, so `ssh` then ignores the config of the
system as well. Relative paths in `Include` still start in `~/.ssh`. If the file is missing or cannot be read, that is
the reason shown, and no other file takes its place. Once such a machine is saved, older versions of `qcrew` refuse
`state/machines.json`.

**Another ssh:** `qcrew` starts the `ssh` in your `PATH`. `ssh program` in the settings under `Terminal` picks
another one for every connection to other machines, without changing your system: choose one of the programs found, with
its version, or type a path. It is saved as `ssh_program`. If that program is missing, `qcrew` says so and takes no
other one. On Windows, the `ssh` of Git for Windows cannot use the SSH agent service of Windows.

**Post-quantum key exchange:** `qcrew doctor` names the key exchange of each saved machine that is on, and whether it is
post-quantum, so that traffic recorded today cannot be read with a quantum computer later. If it is not, it says which
side offers no such method: choose a newer `ssh` here, or update OpenSSH there. This is a hint, the connection works as
before. It is about the key exchange only, not the signatures used to log in. For this, `ssh` connects once more and
stops before any login.

**Installing on the target:** in a terminal, `add` and `--remote` offer to install the version you run if `qcrew` is
missing or older there, `reconnect` does so when it fails for that reason. The answer is no unless you say yes, and
without a terminal nothing on the target changes. The target needs its own `qcrew`, so that spaces and agents go on
there without your machine. Your machine downloads the release for the system of the target, which the question names,
checks its signature and checksums and transfers it, so the target needs no internet. It goes to `~/.local`, on Windows
to `%LOCALAPPDATA%\Programs\qcrew`, without `sudo` or administrator rights, is checked there and replaces the old
program in one step. Windows does not let a running program be replaced, so there it is moved aside first. The `PATH` of
the target is not changed. A `qcrew` that was installed some other way is left alone. After an installation `qcrew`
offers to restart the servers that already run there, and their programs go on. If you decline, each keeps the version
before until its session is opened, see below.

**After an update there:** connecting is enough. `--remote`, `add` and the user interface replace the server of the
session if the `qcrew` installed on the target is newer, as described for an older server under [Sessions](#sessions).
Windows that others have open there come back by themselves. If the server has to stay, you are connected to it all the
same, and a notice says why. The `qcrew` on the target does this, so it has to be of a version that can.

### In the user interface

A plain `qcrew` also connects to all saved machines that are on, starts `qcrew` there if it does not run, and follows
them in the background. It opens on the one you looked at last. Lost connections come back by themselves. Until then the
last picture stays and takes no input.

- **Lists:** with a saved machine, every machine is a section of its own, below a heading that says how its connection
  stands. The pinned spaces of all machines stand above them under `Pinned`, each with the name of its machine and only
  there, also after a restart while a machine is not reached. Drag them into any order. A click on a heading collapses
  its section, which then shows the most urgent status and the number of its spaces. If the machine needs a login, the
  click leads to `Sign in`. A right click or a long press on the heading of a machine opens its menu, with `Machines`
  among the entries.
- **Settings, Machines:** every saved machine with its state, its address and the reason if it is not connected. The
  switch turns it off and on: one that is off stays here and leaves the sidebar. `More` reconnects, renames and removes
  it, and sets whether it is updated automatically. Neither switching off nor removing ends anything over there.
- **Adding:** pick a name from your ssh config or enter the address once. The list follows `Include`, shows the file of
  each name, leaves out patterns, and runs and changes nothing. A picked name is saved as it is, so `ssh` reads the rest
  on every connection. `Other file` picks another config file: type its path, `tab` completes it, `enter` or a click
  opens a folder or takes a file. The form uses no such file. It saves `ssh://user@host:port` without the empty fields,
  an IPv6 address as `user@address` without a port. If `qcrew` is missing or older there, a dialog names the system
  there, the version, the target and the place, and installs only if you agree, see above. `Set up qcrew` does the same
  for a saved machine whose `qcrew` does not fit.
- **Automatic updates:** with `Install new versions` on, connecting to a saved machine first brings an older `qcrew`
  there up to your version, without asking: it is downloaded, put there and checked as above, the server is replaced,
  all programs go on, and a hint names the machine and the version. It never replaces a newer version, one that cannot
  be compared, such as a development build, or a `qcrew` installed some other way, which is only reported. If it fails,
  you are connected to the version there and told once. `More` under Settings, Machines leaves one machine out, `Do not
  update automatically`. Commands, file transfers, previews and `--remote` never update a machine.
- **Different versions:** they only block what the older side lacks, and the message names both versions and the older
  side. Where `qcrew` can help, it has a button: `Update qcrew there` asks before it installs, or only connects anew if
  a newer program is installed there already. `Update qcrew here` asks before it updates this one, and the text and
  cursor of open prompts come back afterwards. Nothing is sent by itself. If connecting anew could not replace a
  server, `Restart it there` asks before it restarts it, and `Open Doctor` checks and repairs the one here. Where no
  button can help, such as with `--remote`, the message says what to do.
- **Signing in:** `ssh` asks for the password in a tab of its own on this machine, and `qcrew` never sees it. The
  login stays after the tab has closed, also through `ProxyJump` or `ProxyCommand`. On Windows
  and with `ssh_options: false` a login cannot be shared, so there `ssh` has to log in without asking, for example with a
  key in an agent. For a new host key, `ssh` shows its fingerprint in the tab and asks you, on every system.
- **Paths:** a path copied on one machine goes into a pane on another only after a question. For a path from elsewhere,
  such as a dropped file, a hint names the machine it went to.

### Copying files between machines

Copy entries in `Files` on one machine, go to a space on another one and paste them there, or use the two panes of the
[Files window](#the-files-window), where you can also drag them from one to the other. What you cut or drag is copied too,
and the originals stay. Both have to be connected, but neither has to be the one you sit at. On your own machine, `Send to`
picks another machine and a folder there instead.

- If names are taken, `qcrew` asks once for all of them: `Keep both` gives the new ones another name, `Replace` takes the
  place of files and joins folders, `Skip` leaves them out. `Cancel` copies nothing.
- The status line shows the progress. A click on it, or `Transfers` in the list of actions and in the switcher of the
  narrow view, opens a window with everything that is or was copied. `Stop` ends a transfer, `Try again` goes on with what
  is missing. You can go on working meanwhile, also on another machine.
- What cannot be copied is named there one by one, and the rest goes on: files you may not read, or names that Windows
  does not allow. Links are copied as links. Sockets, pipes and devices are left out, and so are files that need `sudo`,
  except within one machine, where `qcrew` [asks for it](#files-that-need-sudo).
- A file gets its name only once it is complete, and nothing half copied is left when you stop or a connection breaks
  off. If the line only falls silent, the target gives the unfinished file up after five minutes. What a crash has left
  there, a `.qcrew-copy-*.tmp` file, goes with a later copy of files into that folder, once it is a day old.
- The files go through the `qcrew` you use, on a connection of their own that ends with the last transfer. Only within one
  machine they stay there, see [`Files`](#files). Detaching, switching off a machine or closing the last space asks
  first while files are being copied.
- Both machines need a version of `qcrew` that can copy files. If one is too old, `qcrew` names it and offers the update,
  see [In the user interface](#in-the-user-interface).
- With `--remote`, files can be copied within the target, uploaded to it and downloaded from it.

#### Comparing between machines

`Compare with...` in [`Files`](#files) also takes a folder or file of another connected machine. Each machine computes
the checksums of its own files, so contents go over the network only for a diff you open. If `qcrew` on one of them is
too old for this, it is named and offered the update.

#### Upload and download

Both are about the machine `qcrew` runs on, and the window that opens names both machines in its title. They need no
server there, so they also work with `--remote`.

- **With a desktop**, the file dialog of Windows, macOS or Linux opens. `Upload` asks for one or more files, and
  `Upload folder here`, in the menu of an entry, for a folder. Linux needs `zenity`, `matedialog` or `qarma` for that.
  You can go on working meanwhile. Only one dialog is open at a time, and it closes when you detach.
- **Without a desktop**, or without such a program, `qcrew` shows the files in a window of its own. Type a path, which
  `tab` completes, or go through the folders. `space`, or a click on a file or on the box of a folder, marks what to
  upload, in as many folders as you like. For a download, open the folder and press `Download here`.
- **Through SSH:** if you have started `qcrew` on a server, these are the files of that server, and the window says so.
  That way you copy between the server and a third machine. For the files of the computer you sit at, run `qcrew` there
  and [add the server](#in-the-user-interface). Such a session counts as one without a desktop, except on Linux with a
  forwarded display.
- After a download, `Show in folder` under `Transfers` shows it in Explorer, Finder or the file manager of a Linux
  desktop.

### Rules for all of it

- **Logging in:** only `--remote`, `add`, `reconnect` and the tab of `Sign in` let `ssh` ask for a password or
  passphrase. Everything else fails instead of asking.
- **Host keys:** unknown host keys are refused outside of that tab, changed ones always. Check them yourself with `ssh`,
  with `-F` for a machine with a config file of its own.
- **SSH files:** `qcrew` only reads them, and keeps and shows nothing of them but names and paths. The same name in two
  files stands for two machines.
- **Status:** `reachable`, `auth required`, `error` or `disabled`. It starts no server on the target and gives up after
  20 seconds. The command ends with status 1 if a machine cannot be used.
- **A remote session:** it keeps running on the target when you detach or the connection breaks off, and `qcrew` then
  names the command that opens it again. The settings of the machine you sit at apply to what you see, the ones of
  the target to what its server does, such as `scrollback_lines`. `--remote-keybindings server` takes `keys`,
  `commands`, `prompt_key` and `image_paste_key` from the target.
- **Images:** `ctrl+v` sends the image on your clipboard to the target, and so does dropping an image file on the
  terminal. The program in the pane gets the path of the copy there. See below.
- **Previews:** a page of another machine opens in the browser of the machine `qcrew` runs on, without a port forward.
  Only if you started `qcrew` on a server through SSH, the port has to be forwarded, see
  [Preview in the browser](#preview-in-the-browser).
- **Commands:** `--machine NAME` sends any command that controls a session to a saved machine, such as
  `qcrew pane read w1:p1 --machine build`. The session is the one saved with the machine unless `--session` names
  another, and it has to run. Paths have to be absolute, on that machine. Such a command never asks for a password.
  It ends with status 5 if the machine cannot be reached. If the connection breaks off after the command was sent, it
  may have taken effect and is not repeated.
- **In a pane:** `--remote` counts as opening a session inside another, see `allow_nested`.

By default `qcrew` adds its own options to `ssh`: compression, keepalives, a connection timeout and a shared connection
of its own, which also keeps a login for ten minutes (not on Windows). `ssh_options: false` leaves only what keeps
`ssh` from asking in the background and from accepting unknown host keys.

### Images for a program on another machine

A program on another machine cannot read your clipboard or your files. In a remote session `qcrew` therefore sends the
image when you press `ctrl+v`, when your terminal pastes nothing because the clipboard only holds an image, or when you
drop one image file on the terminal. It never does so because a program asks for it. You can go on typing meanwhile, the
path appears when the image has arrived.

- Without an image on the clipboard `ctrl+v` goes to the program as always. It also does in a session on your own
  machine and with an older `qcrew` on the target. `image_paste_key` sets another key, `""` for none.
- PNG, JPEG, GIF, WebP and BMP up to 16 MiB are sent. For a larger image a message says that it was not.
- The copy is in `state/sessions/NAME/pasted/` on the target, readable only by you, and is removed when the session stops
  there. Restarting the server for an update keeps it. If the connection breaks off on the way, nothing is left.
- The clipboard is read with `wl-paste` or `xclip` on Linux, through PowerShell in WSL, with `osascript` on macOS and
  directly on Windows. If you reach the machine `qcrew` runs on through SSH yourself, only a forwarded X11 display works.

## Build

Requirements: Go 1.26.8, Zig 0.17.1, [just](https://github.com/casey/just), a C compiler for cgo and
`pkg-config`. On Windows, run `just` from a shell with `bash`, such as Git Bash.

```sh
just deps        # build libghostty-vt from third_party/, fetch Go modules
just run version
just test-fast   # format, vet and tests
```

The source of libghostty-vt is part of this repository, with the packages it needs and the changes of this project.
`just deps` builds it with Zig into `build/`, again whenever that source changes. See
[third_party/README.md](third_party/README.md) for where it comes from and how to update it.
Further recipes: `test-changed` (the fast tests of the packages changed since `origin/main`, as a pull request runs
them), `test-repeat` (new and changed tests five times), `test` (all tests, as in the final check), `snap-update`
(rewrite screen snapshots), `build-all` (programs for Linux and Windows on Linux, for macOS on macOS,
into `build/dist`) and `scenarios` (test such a program from the outside). `build-all` also builds two versions with the
build tag `qcrew_update_test`, which take the release server and its key from the environment so that the scenarios can
test an update. They are never released.

`QCREW_REMOTE_BINARY=path/to/qcrew` installs that program on another machine instead of a release, which a development
build has none of. It has to be built for the system of the target.

## Settings and data

Everything lives under `~/.qatlas/crew/` (override with `QCREW_HOME`): `config.yaml` for settings, and the folders
`state/`, `cache/`, `run/`, `logs/`, `plugins/`, `tmp/`, `sentinel/`, which holds the switch, rules and logs of
[Sentinel](#sentinel), and `tools/`, which holds programs downloaded with your consent, such as Node.js. To remove
that Node.js, switch Sentinel off or install Node 22 or newer, then delete `tools/node/`. `qcrew` creates the folders
itself, readable only by you (`0700`, files `0600`) on Linux and macOS.

The [favorites](#the-files-window) are in `~/.qatlas/files/favorites.yaml` on the machine `qcrew` runs on, not below
`QCREW_HOME`, also if Qatlas Files is not installed. You may edit the file: a change from `qcrew` keeps comments, tags
and unknown fields.

Every new pane gets a folder of its own for temporary files in `tmp/`, named to its programs with `TMPDIR` on Linux and
macOS, `TEMP` and `TMP` on Windows, and `CLAUDE_CODE_TMPDIR`. A value you set for a pane yourself wins. The folder goes
when the pane is closed, read-only files and folders in it included. It stays while processes of the pane still run,
known services such as tmux included, and on Linux and macOS while a socket in it takes connections, such as that of an
`ssh-agent`, or this cannot be told. It goes once `qcrew` has ended the processes, else at a later close of a pane or at
the next start of the server. `qcrew` cannot see every process, see `qcrew leftover list` under [Sessions](#sessions):
such a process does not keep the folder unless it serves a socket there. Programs that write to `/tmp` whatever the
variables say are not reached. A pane keeps the temporary folder of the system if the path of its own would be longer
than 70 bytes, which Unix sockets could not bear. `terminal_temp_folder: false`, or `Own temp folder` on the settings
page under `Terminal`, turns the folders off for new panes. `qcrew doctor` warns if `tmp/` has grown large.
`qcrew session delete` removes the folders of the session too and names those still in use, which stay.

The field on top of the settings page searches all sections by name, explanation and value. A match is changed right
there; a section with its own content, such as `Machines`, has a button that opens it. `ctrl+f` jumps into the field,
and `esc` clears it before it closes the page.

`Large files` holds the limits of [long files and functions](#large-files): for all projects, or only for the one you
work in. There you set lines, characters and branches, the folders to leave out, whether anything is shown at all,
whether `Tell the agent by itself` is on (off at first), and remove allowed sizes. An empty field means no limit for all
projects and the value for all projects in a project, where `0` means no limit. `Reset` goes back one level. The values
are not in `config.yaml` but in `~/.qatlas/limits.yaml` on the machine of the project, which other Qatlas tools share.
Nothing is written into the project, and a file that is damaged or newer is left as it is.

`files_show_hidden` and `files_show_git` say whether `Files` shows hidden entries and `.git`, both `false` at first.

`icons` chooses how the icons of the buttons, of the list of actions and of the entries in `Files` show, also on the
settings page under Appearance. `auto`, the default, shows pictures where the terminal draws images and symbols elsewhere. `nerdfont` shows
the glyphs of a [Nerd Font](https://www.nerdfonts.com) instead of the symbols, so choose it only if the terminal uses
such a font. `symbols` never draws pictures.

Own rules for detecting what an agent is doing go into `agent-detection/` in the same place, one `<agent>.toml` each. A
server reads them when it starts and with `qcrew agent reload-rules`, and ignores a broken file. `qcrew agent rules`
lists the rules a running session uses, with their source, version and the reason a file of yours is ignored.
`qcrew agent explain AGENT` shows which rule matches and where it comes from.

A server also fetches newer rules from this repository when it starts and every 30 minutes, so that a changed agent does
not need a new release:
<https://raw.githubusercontent.com/castrowithcee/qatlas-crew/main/internal/agent/manifests/>. Only newer, valid files
replace the rules in use, also in running panes. They are kept in `cache/agent-detection/` for starts without a
network. Your own files always win. `agent_rules_url` names another `https://` folder, `agent_rules_update: false`
stops fetching; rules fetched before stay in use until you delete that cache folder.

A client looks for a new version of qcrew when it opens and now and then while it is open, asking the release server at
most twice a day, with `update_auto` also at a start once the last answer is an hour old. The answer is kept in
`cache/update.json`. `update_check: false` stops these looks, the action `update` still looks when you use it.

`save_contents: true` lets each server keep what its panes show in `state/sessions/NAME/contents/`, one file per pane,
for the time after a [restart of the machine](#sessions). These files can hold secrets, see there. A server saves panes
that have changed about every ten seconds and when it stops, up to `scrollback_lines` and 32 MiB of text per pane. The
file of a pane goes when the pane is closed. `false`, the default, saves nothing and deletes the files of all sessions:
at once after a change on the settings page or `Reload config`, within seconds after a change in the file while a server
runs, else when the next one starts. While the file or this setting has an error, nothing is saved and nothing deleted.

The command of each pane and the full screen program in front of it, with their arguments, are saved in
`state/sessions/NAME/state.json`, which only you can read. `restart_programs` says whether such programs run again after
a [restart of the machine](#sessions). The server reads it when it starts; while the file or this setting has an error,
they are only typed.

The session an agent has told, its ID or the path of its file, is saved there too. `resume_agents` says whether agents
continue their conversations after a restart; while the file or this setting has an error, they do not. A session ID
that starts with `-` is never used, so that no agent reads it as an option.

`worktree_directory` is the folder where new worktrees are suggested, with one folder per repository.

`default_shell` is the program of a new pane that is given none, by name or path. Empty takes `$SHELL`, then
`/bin/sh`; on Windows `pwsh.exe`, then `powershell.exe`. A shell that is not there leaves the pane with the reason and
`Try again` (`qcrew pane retry`). `shell_mode` says whether it is a login shell: `auto` (the default) on macOS only,
`login` or `non_login`. Both also count for a pane that is restored, unless it was opened with a shell of its own.

`new_cwd` says where a new pane, tab or space starts that is given no folder. `follow`, the default and what an empty
value means, takes the folder of the pane used last: of the pane you split, else of the pane last used in the space,
and for a new space in the space you last used. That is the folder of the program in the foreground, so also that of a
shell inside the shell; on Windows it is the folder of the shell. `home` takes your home folder, `current` the folder
of the server, and any other value is a folder, where `~` is your home folder and a relative path starts at the folder
of the server. A folder that is not there gives your home folder instead. In a worktree group new tabs and panes still
start in the worktree. The server reads these three settings, from the file on its machine, for panes opened afterwards.

`Settings` in the menu, in the list of actions or in the switcher of the narrow view open a page with the settings by
section. A change applies at once, without a restart, and is written to `config.yaml`; comments, order and all other
entries stay. Click a value or move with the arrows and press `enter`, `tab` changes the section. A switch flips; a
field with `▾` opens a list that stays while you try values, with the mouse or the arrows, until a click beside it,
`esc` or `enter`. A number or path is typed and `enter` keeps it. The version before a change is kept in `backups/`
beside the file. The page never writes a file with broken syntax or an unknown format number and names the reason. A
file changed in the meantime is read again, not overwritten. Keys are set under [`Keys`](#your-own-keys); `commands`, the
sound files and `agent_rules_url` are edited in the file.

`theme` colors the whole user interface and, with `terminal_colors: theme`, what programs in the panes leave to the
terminal. The default `auto` follows light and dark of the terminal with `qatlas light` or `qatlas dark` and changes
with it; until a terminal says which it is, `qatlas dark` shows. `qatlas pastel` is a softer dark theme. `terminal` takes
the colors of your terminal. The other values are
`catppuccin mocha`, `catppuccin latte`, `nord`, `atom one dark`, `atom one light`, `rose pine`,
`rose pine dawn`, `selenized dark`, `selenized light`, `tomorrow night`, `tokyo night`, `tokyo night day`, `dracula`,
`gruvbox`, `gruvbox light`, `solarized`, `solarized light`, `kanagawa`, `kanagawa lotus` and `vesper`. A change on the
settings page shows at once, one made in the file after `Reload config`.

`terminal_colors` is `Terminal colors` under `Appearance`. With `theme`, `like the theme` on the page and the default,
the foreground, the background and the 16 basic colors of every terminal come from the theme, and programs that ask for
colors or for light or dark are answered with them. Colors a program sets itself stay, as do those of the 256-color
palette from 16 on. With `terminal`, `like your terminal`, the terminals keep the colors of your terminal; only then a
background picture or transparency of your terminal shows in them. The theme `terminal`, terminals with 16 colors and
`NO_COLOR` keep the colors of your terminal either way.

The cursor of your terminal stands where the program of the focused pane has it, also while the program hides it, so that
input methods for Chinese, Japanese or Korean open their window there. It has the shape of your terminal until a program
sets one. `host_cursor` says which cursor you see: `native` is that of your terminal, `drawn` is a reversed cell that
`qcrew` draws itself, and the default `auto` draws on Windows and WSL and is `native` elsewhere. On Windows a new
position also shows only once the program has left the cursor there for 20 ms, at most 100 ms later, so that redraws do
not make it jump.

Two aids for input methods are off by default. `reveal_hidden_cursor_for_cjk_ime` shows a steady block where the focused
program hides its cursor, for input methods that only follow a visible one; programs that draw no cursor of their own
then show an extra one. `switch_ascii_input_source_in_prefix` switches to ASCII input in the list of actions until you
type there, in copy and resize mode and in menus and dialogs without a text field, and switches back afterwards. On
macOS it selects the ASCII capable keyboard layout, on Windows it toggles the Korean input method (others are left as
they are), elsewhere it does nothing.

`window_title` is the title of the window of your terminal while you are attached. `{hostname}` stands for the machine of
the space, `{workspace}` for the space, `{tab}` for the tab, `{pane}` for the name you gave the pane and
`{terminal_title}` for the title its program set. `{{` and `}}` are plain braces. `""` leaves the title alone. After
detaching, terminals that can remember a title show the earlier one again.

`config.yaml` is YAML and must start with a format number. A missing setting uses its default. A wrong setting or a file
with an unknown format number does not stop `qcrew`: the default applies and the error is shown with its line and the
next step. The server reads the file when it starts, after a change on the settings page and with `Reload config` in the
menu. `scrollback_lines` applies to panes opened after that, the two `agent_rules` settings at once,
`mouse_scroll_lines` and the `pane_` settings too. `theme`, `terminal_colors`, `window_title`, the other mouse
settings, the `notify_`, `tab_` and `sidebar_` settings, `status_indicators`, `prompt_new_workspace_name`, `redraw_on_focus_gained`, `tooltips`,
`confirm_close`, `close_ends_leftovers`, `narrow_width`, `status_line`, `snippet_run`, `sudo_keep`,
`sudo_ask_shared`, `preview_port`, `show_agent_labels_on_pane_borders`, `update_check`, `update_channel`, `update_auto`,
`prompt_key`, `prompt_layout`, `prompt_always_open`, `image_paste_key`, `keys`, `commands`, `ssh_options`, `ssh_program`, `host_cursor`,
`reveal_hidden_cursor_for_cjk_ime` and `switch_ascii_input_source_in_prefix` are read by the client, from the file on
the machine you sit at, when it attaches, after a change on its settings page and with `Reload config`.

The command line works with the same file:

```sh
qcrew config check        # what is wrong, with line and reason; exit code 1 if anything is; needs no server
qcrew config reload       # make the running session read the file again, exit code 1 if anything is wrong
qcrew config reset-keys   # copy the file, then remove `keys` and `commands`; all other lines stay
qcrew config defaults     # print a file with all defaults, as qcrew --default-config does
```

```yaml
format: 1
theme: auto               # colors of the user interface, see above
terminal_colors: theme    # theme, or terminal to keep the colors of your terminal in the panes
window_title: "{hostname}: {workspace}"   # title of the terminal's window, "" for none
scrollback_lines: 10000   # 100 to 1000000
file_editor: builtin      # builtin, or external for $VISUAL or $EDITOR in a tab of its own
worktree_directory: ~/.qatlas/crew/worktrees/   # new worktrees, one folder per repository; absolute or ~/
confirm_close: running    # ask before closing a tab or pane: running, always or never; never also for spaces
prompt_new_workspace_name: false   # true: a new space asks for its name
tab_ask_name: true        # whether a new tab asks for its name
tab_close_sign: active    # which tabs have the close sign: active, every or none
tab_min_width: 8          # least width of a tab in columns: 4, 8 or 12
close_ends_leftovers: false  # true: closing a terminal ends what detached from it, but no known services
sidebar_content: tabs     # tabs, or stacked for the spaces above the agents
sidebar_when_hidden: strip  # what collapsing leaves of the sidebar: strip or gone
sidebar_width: 26         # until the edge is dragged; 1 to 65535
sidebar_min_width: 18     # not above sidebar_max_width
sidebar_max_width: 36
sidebar_start_collapsed: false   # true: collapsed until you expand it
status_indicators: dots   # dots or symbols
redraw_on_focus_gained: true   # draw everything again when the terminal gets the focus back
tooltips: true            # explain a button when the pointer rests on it
pane_borders: off         # always or off
pane_scrollbars: true     # false: programs get the column of the scrollbar too
show_agent_labels_on_pane_borders: true   # false: the title of the program
terminal_images: true     # whether programs in new panes may show images
default_shell: ""         # program of new panes, "" for that of the system
shell_mode: auto          # login shell: auto (on macOS only), login or non_login
new_cwd: follow           # where new panes start: follow, home, current or a folder
save_contents: false      # whether what panes show is saved for after a restart of the machine, secrets included
restart_programs: true    # whether full screen programs run again after a restart of the machine
resume_agents: true       # whether agents continue their conversations after a restart of the machine
resume_agents_delay_ms: 100   # pause between the starts of two agents, 0 to 60000
narrow_width: 64          # up to this width the narrow view shows; 20 to 200
status_line: true         # the line at the bottom with the state of the folder you work in
snippet_run: true         # whether a snippet can be run at once, not only inserted
sudo_keep: 5m             # how long sudo stays open in Files: once, 5m, 15m or connection
sudo_ask_shared: true     # whether Files asks before it uses sudo where others may write
preview_port: 0           # port for previews in the browser; 0 takes a free one, or 8765 where no browser can be reached
host_cursor: auto         # auto, native or drawn, see below
reveal_hidden_cursor_for_cjk_ime: false     # show the cursor also where a program hides it
switch_ascii_input_source_in_prefix: false  # ASCII input while keys are commands; macOS and Windows
prompt_key: ctrl+g        # opens the prompt editor: with ctrl or alt, or f1 to f12; "" for none
prompt_layout: line       # how the prompt editor opens: line, below, sidebar, free or large; your last choice
prompt_always_open: false # a line to write in under every agent, all the time
image_paste_key: ctrl+v   # sends an image of the clipboard to another machine; like prompt_key
mouse_capture: true       # false: your terminal keeps the mouse unless a program asks for it
copy_on_select: true      # false: the selection stays and ctrl+c copies it
mouse_scroll_lines: 3     # lines per step of the wheel, 1 to 65535
right_click_passthrough_modifier: ""   # keys that send a right click to the program: ctrl, alt, super, meta, hyper
agent_rules_update: true
update_check: true        # whether a client looks for a new version of qcrew
update_channel: stable    # stable, or preview with release candidates too
update_auto: false        # install a new version when qcrew starts
allow_nested: false       # whether qcrew opens a session in a pane of qcrew
ssh_options: true         # whether qcrew adds its own options to ssh for other machines
ssh_program: ""           # absolute path of the ssh for other machines; "" takes the one in PATH
agent_rules_url: https://raw.githubusercontent.com/castrowithcee/qatlas-crew/main/internal/agent/manifests/
notify_delivery: off      # off, crew, terminal or system
notify_delay_seconds: 1   # how long a status has to last before it is told; 0 to 3600
notify_position: bottom-right   # corner of the message of crew: top or bottom, each with left or right
notify_sound: false
notify_sound_path: all.wav              # own file for both sounds; without these three lines the system sounds play
notify_sound_done_path: done.wav        # relative to the folder of config.yaml
notify_sound_request_path: request.wav
notify_sound_agents:      # per agent: default, on or off
  codex: off
notify_copied: true       # whether a hint shows after copying
notify_copied_position: bottom-center   # top or bottom, each with left, center or right
```

### Notifications

`qcrew` can tell you when an agent needs an answer or has finished, once that has lasted `notify_delay_seconds`,
one second by default. It says nothing about
the tab you look at. While your terminal does not have the focus, `terminal`, `system` and the sound count that tab too.

- `crew`: a short message at `notify_position`, the lower right by default, that goes away by itself. A click goes to
  the pane. The narrow view always shows it at the lower right.
- `terminal`: the notification of the terminal (OSC 9 in Ghostty, iTerm2 and WezTerm, OSC 99 in kitty).
- `system`: `notify-send` on Linux, `terminal-notifier` or `osascript` on macOS, a toast through PowerShell on Windows.
  Only on Linux does a click go to the pane, and only if `notify-send` and your notification service support actions.

Sounds are played with `paplay`, `pw-play` or `aplay` (WAV and AU only) on Linux, `afplay` on macOS and PowerShell
(WAV only) on Windows. Where a way or a program is missing, and in a session through SSH, `qcrew` shows the message
itself or rings the terminal bell.

A script or a long build can tell you something too:

```sh
qcrew notification show "Build failed" --body "api" --position top-right --sound request
```

It goes to the client of the session in front, the one that acted last, by the way of `notify_delivery`, also about the
tab you look at. `--position` is a corner of the short message of `crew` (`top-left`, `top-right`, `bottom-left` or
`bottom-right`) in place of `notify_position`, `--sound` is `none`, `done` or `request` and plays unless `notify_sound` is off. Title and body lose
escape sequences and control characters and are cut after 80 and 240 characters. The command prints `shown` and a
`reason`: `shown`, `disabled` (`notify_delivery` is `off`), `rate_limited` (one a second, and none while another is on
its way), `busy` (another message shows) or `no_foreground_client` (no client that can show it). It fails if the client
does not answer within five seconds.

Saved state files carry a format number too. A file with an unknown number is reported and never overwritten.

## License

AGPL-3.0, see `LICENSE`. Third-party components are listed in `THIRD_PARTY_NOTICES.md`.
