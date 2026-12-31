<!--
What is new in each release, newest first. The program carries this file and every release publishes it.
Before a release, add a section "## vX.Y.Z" for exactly that version, or the release build fails.
Under it, each piece of news is a "### Title" with one sentence below, and "### Fixed" holds "- " lines, which show
as one paragraph. Write for users, without internal numbers or names.
-->

## v0.5.0

### A window for all your files
`Files` in the new row at the top shows the folders of all connected machines, whatever space you are in, with tabs, favorites, recent folders and a path you can type.

### Two folders side by side
`Two panes` in that window shows a second folder beside the first, on the same machine or another one, to move and copy files between them.

### Drag, cut and paste files
Drag files onto a folder or into the other pane, or cut and paste them; `ctrl+x` cuts in `Files` now, and `Move`, which had that key, is in the menu and above a selection.

### Deleted files go to the trash
`Delete` in `Files` uses the trash of the machine the file is on, and `Trash` lists what is in there and puts it back.

### Undo for files
`ctrl+z` takes back one change after the other: creating, renaming, moving, deleting and copying within a machine.

### Rename several files at once
Select them and press `f2` to edit all names in one window, one line for each.

### Owner and permissions
`Permissions` in the menu of files and folders changes who may read, write and run them, also for everything inside and for the access lists of Windows.

### `sudo` for more changes of files
On Linux and macOS, `Files` offers `sudo` also for creating, renaming, moving, copying and deleting, and asks first where others could interfere.

### Look into archives
ZIP and TAR files open in `Files` like folders, so that you can read and copy what they hold without unpacking them.

### Compare folders and files
`Compare with...` shows what differs between two folders or files, also between two machines.

### See what takes the room
`Disk usage` lists what a folder holds by size, the largest first.

### Markdown, formatted
Markdown files show headings, lists and tables as you read and edit them, and `Source` shows the plain text.

### Passwords and keys without another tool
`Generate` puts a new password, key or UUID into a file, and `Fill values` fills the empty ones of an env or Compose file.

### Clone a repository
`Clone repository` in the window of `New space` clones into a new folder on any machine and opens it as a space.

### Compare commits and branches
`Compare` in `Git` shows what differs between two commits or what a branch would bring.

### Who changed each line
`Blame` shows commit, date and author before each line of a file and leads to its version before that change.

### Discarded changes come back
`Discard` in `Git` puts the file as it was into the trash and offers `Undo`.

### Open the files a terminal names
Paths of files and folders in a terminal show in color: ctrl+click opens them, at the line that is named, and a right-click offers more.

### Put selected text in a terminal
`Put in a terminal` takes a command you have selected, such as one from an agent, to a free terminal, where you read it and send it yourself.

### A row for all of Crew
The menu, `New space`, `Files`, `Actions` and full screen are in one row at the top now, and `Overview`, `Files` and `Git` of the project are icons beside the tabs.

### The second sidebar folds away
`Collapse` hides it with all its views, and a click on an icon brings it back as it was.

### Edit prompts in the second sidebar
The new layout `Sidebar` keeps the prompt of the agent in front beside your terminals, and takes the place of `Beside`.

### Your theme in the terminals too
`qcrew` starts in a new theme, and programs in the terminals take the colors of the theme; choose `like your terminal` for `Terminal colors` in the settings to keep yours.

### A tour to start with
`Take the tour` in the menu points at the places of the screen one after the other.

### The agent on its tab
A tab shows the icon of the agent that runs in it.

### See where right-clicks go
A mouse in the status line says whether right-clicks in the terminal go to its program, and a click on it switches that.

### Choose the `ssh` for other machines
Pick another `ssh` under `Terminal` in the settings, and let `Doctor` tell whether the key exchange with each machine can withstand quantum computers.

### Sentinel checks skills in Claude Code
With Claude Code 2.1.332 or newer, the commands that a skill runs as it loads are checked too; renew the hook in the settings if you use Sentinel already.

### Fixed
- A prompt for Codex that exactly fills a row is no longer reported as not shown and comes back without an extra line break.
- Snippets with values are refused in shells that read quotes in another way, such as `nu` and `tcsh`, where a value could run as a command.
- In `Files`, a key no longer acts on an entry that the wheel has scrolled out of sight, but brings it back first.
- The wheel goes on scrolling the settings at the end of a list of snippet sources.

## v0.4.0

### Groups with their own tabs
Split a space to the right, left, up or down into groups that each have their own row of tabs, and drag tabs from one group to another.

### One terminal in each tab
A tab shows exactly one terminal; terminals that shared a tab before get a tab each in the same group, and their programs go on.

### Overview, Files and Git in a second sidebar
Keep them beside your terminals, drag their tabs to arrange them or move the sidebar to any side, and show one over the whole space with `□`.

### Files and diffs in tabs
A file you open shows in a tab of its own, and so do the diffs and commits you pick in `Git`, so that you can put them beside a terminal.

### Agents of other spaces beside your terminals
Drag an agent from the sidebar or pick `Open beside` to work with it here, while it stays in its own space.

### Start and install agents from Crew
`New agent` starts an agent in the folder of the space, and `Settings`, `Integrations` installs a missing one after showing you the command.

### Sentinel guards against dangerous commands
Switch it on in the settings to have commands of agents checked in Crew, so that those that would destroy work or read secrets are refused with a reason.

### One search for everything
`ctrl+space` finds actions, settings, spaces, tabs, agents and snippets as you type, and shows a short list of what fits before that.

### Your own keys, set in the settings
`Settings`, `Keys` lists every action with its keys, records new ones as you press them and says what has a key already.

### A line that grows as you write to an agent
`Edit prompt` or `ctrl+g` opens a line under the agent that grows with your text, where `enter` starts a new line and `ctrl+enter` or `Send` sends it; `Always open` in the settings keeps it there for every agent.

### Pasted text opens in full
In Claude Code and Codex, a long paste that the agent shows folded opens in full when you edit the prompt, if you pasted it in `qcrew`.

### Snippets in a folder, with scripts
Snippets are single files in `~/.qatlas/snippets/` now, may have several lines, comments, defaults and choices, and can be scripts that also run on your other machines; those you have are taken over.

### Snippets on all your devices
Connect a private repository in the settings to keep your snippets the same everywhere, turn on further sources such as those of a team, and see in the status line whether all is synced.

### Save what you see as a snippet
Select text in a terminal and pick `Save as snippet` in its menu, also where a program such as an agent does the selecting itself.

### Pack, unpack and download as ZIP
`Files` packs entries into an archive and unpacks one, and in a space on another machine it downloads several entries or a folder as one ZIP file.

### Preview files in your browser
Show HTML, SVG and PDF files and pictures in your browser, also from another machine, and see changes at once.

### Nothing left behind by a terminal
Closing a terminal names the processes that would go on without it and can end them, `Leftover processes` lists all of them, and each terminal has a temporary folder that goes with it.

### Updates on your terms
Let `qcrew` install new versions when it starts, also on saved machines as you connect to them, and choose `preview` to get release candidates too.

### Pinned spaces of all machines together
Pinned spaces stand at the top under `Pinned`, whichever machine they are on.

### Sessions in the menu
`Session` in the menu lists the sessions of this machine, where you switch to one, start a new one, or restart, stop and delete them.

### Icons, tooltips and a calmer look
Every action has an icon, buttons explain themselves when the pointer rests on them, and windows, menus and messages share one clear style.

### Fixed
- Text copied on Windows no longer begins with an invisible character that made pasted commands fail.
- The wheel scrolls a list without changing what is chosen.
- Lines break between words in editors and texts.
- Full screen programs come back after a restart even if they were not recognized at first.
- A login behind a jump host asks for the password that is missing.
- Splits are even until you move a line yourself.
- `events.wait` accepts every event the catalog names.

## v0.4.0-rc.1

### Groups with their own tabs
Split a space to the right, left, up or down into groups that each have their own row of tabs, and drag tabs from one group to another.

### Overview, Files, Git and single files as tabs
`Overview`, `Files`, `Git` and every file you open are tabs now, which you can put beside a terminal and which come back with the session.

### One terminal in each tab
A tab shows exactly one terminal; terminals that shared a tab before get a tab each in the same group, and their programs go on.

### Agents of other spaces beside your terminals
Drag an agent from the sidebar or pick `Open beside` to work with it here, while it stays in its own space.

### A line that grows as you write to an agent
`Edit prompt` or `ctrl+g` opens a line under the agent that grows with your text, where `enter` starts a new line and `ctrl+enter` or `Send` sends it; every agent keeps its own, and other layouts can be moved and resized.

### A line under every agent for good
Turn on `Always open` in the settings to have the line under every agent; what you type there never answers a question of the agent.

### Snippets in a folder, with scripts
Snippets are single files in `~/.qatlas/snippets/` now, may have several lines, comments, defaults and choices, and can be scripts that also run on your other machines; those you have are taken over.

### Snippets on all your devices
Connect a private repository in the settings to keep your snippets the same everywhere, and turn on further sources such as those of a team.

### All values of a snippet on one page
Fill in all values at once and see above them the line that goes into the terminal.

### Save what you see as a snippet
Select text in a terminal and pick `Save as snippet` in its menu; the selection now stays after copying until you click or press a key.

### Preview files in your browser
Show HTML, SVG and PDF files and pictures in your browser, also from another machine, and see changes at once.

### Icons, tooltips and tidier menus
Every action has an icon, buttons explain themselves when the pointer rests on them, and menus show keys and groups.

### Fixed
- `Menu` and `New space` stay at the top of the sidebar.
- Splits are even until you move a line yourself.
- `events.wait` accepts every event the catalog names.

## v0.3.0

### Copy files between machines
Copy files and folders in `Files` on one connected machine and paste them on another, follow the progress under `Transfers`, and stop a transfer or try again what is missing.

### Upload, download and drop files
`Upload` and `Download` open the file dialog of your system or a window of `qcrew`, and files that you drag from your desktop onto `Files` are copied there after a question.

### Files as a tree that folds open
Folders open in place and stay open, `..` leads up to the root of the file system, entries have icons, and a dot marks folders with changes in them.

### Move, copy or delete several files at once
Select several entries in `Files` and move them, also to another disk or a USB drive, copy or delete them.

### Edit files that need sudo
On Linux and macOS `Files` opens and saves files that only `sudo` may read or write, once you have given your password.

### Check and repair your setup with Doctor
`qcrew doctor`, or `Doctor` in the menu, says what is wrong with versions, settings, terminal, tools and machines, and repairs what is safe once you agree.

### One list of all actions
`ctrl+space` or `ctrl+b` opens a list of everything you can do, to search by typing; the keys that followed `ctrl+b` before are gone, and you can set your own.

### Actions with names and icons in sight
`Files`, `Git` and `Overview` show their actions above the content, and what you can click lights up under the pointer.

### Keys of desktop apps in every text field
Text fields, filters and editors select, copy, paste and undo with the keys you know, and you can select text with the mouse in files, diffs and windows too.

### More room for prompts, and lists that continue
Edit a prompt below, beside or over the panes, where `enter` starts the next item of a Markdown list, as it does in Markdown files.

### Two areas on top of each other
Show two areas such as `Git` and `Files` at the same time.

### New themes and clearer diffs
There are the themes qatlas dark and qatlas light, diffs mark what changed within a line, and the history of Git colors its branches and tags.

### Add machines from your SSH config
Pick a machine from your SSH config or enter it in a form, use another config file for it, and switch machines off and on in the settings.

### Older servers are replaced by themselves
When you open a session on this machine whose server is older, `qcrew` replaces the server by itself and the programs in it go on; coming from v0.2.0, let a running push or pull finish first.

### Fixed
- On Windows no terminal windows flash up any more while `qcrew` is open.
- On Windows the installer works while an older version is still running.
- A sign-in with a password holds behind a jump host too.
- An agent that prints nothing after its start is found.
- An entry in `Files` opens only with a real double click.
- Text read from a pane with colors keeps its gaps.
- Answers of your terminal that arrive in parts no longer end up as typed text.
- Counting the code lines of a repository no longer fails now and then.

## v0.3.0-rc.2

### Files as a tree that folds open
Folders open in place and stay open, `..` leads up to the root of the file system, entries have icons, and a dot marks folders with changes in them.

### Check and repair your setup with Doctor
`qcrew doctor`, or `Doctor` in the menu, says what is wrong with versions, settings, terminal, tools and machines, and repairs what is safe once you agree.

### Move files to another disk
`Move` in `Files` now also works for a second disk or a USB drive, shows its progress under `Transfers`, and removes an original only once its copy is complete.

### Markdown lists that continue by themselves
In the editor for prompts and in Markdown files `enter` starts the next item and goes on counting, and `tab` and `shift+tab` indent it.

### The same keys in every filter and search
Filters of lists and the fields to search and replace select, copy, paste and undo like all other text fields.

### Fixed
- On Windows no terminal windows flash up any more while `qcrew` is open.
- On Windows the installer works while an older version is still running.
- `Apply` writes a prompt with line breaks of its own back when the editor stands beside the agent.
- A sign-in with a password holds behind a jump host too.
- Copied files and folders stay read-only if the original is.
- An unfinished file no longer stays on the other machine for long when the connection falls silent.
- Entries behind a link that is selected too are no longer passed over.
- The search with `*` for the folder to move entries to finds folders.
- The list of actions no longer ends the program in `Files` on another machine.

## v0.3.0-rc.1

### Copy files between machines
Copy files and folders in `Files` on one connected machine and paste them on another, follow the progress under `Transfers`, and stop a transfer or try again what is missing.

### Upload, download and drop
`Upload` and `Download` open the file dialog of your system or a window of `qcrew`, and files that you drag from your desktop onto `Files` are copied there after a question.

### More in Files
Select several entries to move, copy or delete them at once, and open and save files that need `sudo` on Linux and macOS.

### One list of actions
`ctrl+space` or `ctrl+b` opens a list of everything you can do, to search by typing; the keys that followed `ctrl+b` before are gone, and you can set your own.

### Actions in sight
`Files`, `Git` and `Overview` show their actions with names and icons above the content, and what you can click lights up under the pointer.

### Keys of desktop apps
Text fields and editors select, copy, paste and undo with the keys you know, and you can select text with the mouse in files, diffs and windows too.

### Room for prompts and areas
Edit a prompt below, beside or over the panes, and show two areas such as `Git` and `Files` on top of each other.

### Colors
There are the new themes qatlas dark and qatlas light, diffs mark what changed within a line, and the history of Git colors its branches and tags.

### Adding machines
Pick a machine from your SSH config or enter it in a form, use another config file for it, and switch machines off and on in the settings.

### Updates without a detour
When you open a session on this machine whose server is older, `qcrew` replaces the server by itself and the programs in it go on; coming from v0.2.0, let a running push or pull finish first.

### Fixed
- An agent that prints nothing after its start is found.
- An entry in `Files` opens only with a real double click.
- Text read from a pane with colors keeps its gaps.
- Answers of your terminal that arrive in parts no longer end up as typed text.
- Counting the code lines of a repository no longer fails now and then.

## v0.2.0

### Spaces on other machines
Open sessions on Linux, macOS and Windows machines through SSH, with their spaces and agents in the sidebar, where `qcrew` can install and update itself and `ctrl+v` sends an image from your clipboard.

### Back after a restart
Full screen programs start again and agents with an integration continue their conversation, while scripts never start by themselves and what panes showed before comes back only if you switch it on.

### Agents
Integrations for 18 agents, Claude Code and Codex among them, installed under `Settings`, `Integrations`, tell `qcrew` which conversation runs in which pane, and commands and a skill let you and your agents start, prompt and wait for agents.

### Prompts and snippets
`Edit prompt` opens an editor for the prompt of every agent, and snippets keep commands and prompts that you insert or run in a pane.

### Finding your way
`Go to` finds any space, tab, pane or agent, navigate mode moves between them by key, and you can pin spaces, move panes to other tabs and spaces and jump back to the last pane.

### Changes at a glance
A status line shows branch and changes, and `Overview` lists many repositories to filter and sort.

### In the terminal
Programs can show images in their panes in terminals that support them, copy mode marks and counts what a search finds, and holding Ctrl over a web link underlines it.

### Settings and help
A settings page brings themes and the behavior of messages, mouse, panes and sidebar, the list of all keys has a search, and a greeting and notes on what is new help you along.

### On the phone
The narrow view has a large button at the bottom that leads to everything.

### For scripts
There are commands for worktrees, layouts, notifications, settings and detection rules, completion for five shells and a schema of the whole interface.

### Fixed
- Colors of programs reach your terminal unchanged, and programs learn the colors of your terminal.
- Programs get every key event they ask for, such as the release of a key or a modifier key alone.
- The status of an agent is right while you scroll back, stop it or start it.
- A pane whose folder is missing keeps its state and offers to try again.
- Text stays selected and is copied while a program goes on printing.
- Panes reach your current SSH agent, also after you attach again.

## v0.2.0-rc.1

### New
- Other machines: open sessions on Linux, macOS and Windows machines through SSH, keep several connected at once and see their spaces and agents in the sidebar. `qcrew` can install and update itself there, and `ctrl+v` sends an image from your clipboard.
- After a restart of the machine, full screen programs start again and agents with an integration continue their conversation. Scripts never start by themselves. What panes showed before can come back too, off by default.
- Integrations for 18 agents, Claude Code and Codex among them, tell `qcrew` which conversation runs in which pane. Install them under `Settings`, `Integrations`.
- Start, name, prompt and wait for agents by command, and a skill that lets agents control `qcrew` themselves.
- `Edit prompt` opens an editor for the prompt of every agent, not only of Claude Code and Codex.
- A settings page with themes, and settings for messages, the mouse, panes and the sidebar.
- `Go to` finds any space, tab, pane or agent, and navigate mode moves between spaces and panes by key.
- Snippets keep commands and prompts that you insert or run in a pane.
- The narrow view for phones has a large button at the bottom that leads to everything.
- Programs can show images in their panes, in terminals that support them.
- Pin spaces, move panes to other tabs and spaces, and jump back to the last pane.
- A status line shows branch and changes, and `Overview` lists many repositories to filter and sort.
- Copy mode marks and counts what a search finds, and holding Ctrl over a web link underlines it.
- Search in the list of all keys, a greeting at the first start, and what is new before and after an update.
- Commands for worktrees, layouts, notifications, settings and detection rules, completion for five shells, and a schema of the whole interface.

### Fixed
- Colors of programs reach your terminal unchanged, and programs learn the colors of your terminal.
- Programs get every key event they ask for, such as the release of a key or a modifier key alone.
- The status of an agent is right while you scroll back, stop it or start it.
- A pane whose folder is missing keeps its state and offers to try again.
- Text stays selected and is copied while a program goes on printing.
- Panes reach your current SSH agent, also after you attach again.

## v0.1.0

### New
- The first release of Qatlas Crew: sessions that keep running in the background, shown with spaces, tabs and split panes, on Linux, macOS and Windows.
