<!--
What is new in each release, newest first. The program carries this file and every release publishes it.
Before a release, add a section "## vX.Y.Z" for exactly that version, or the release build fails.
Under it, each piece of news is a "### Title" with one sentence below, and "### Fixed" holds "- " lines, which show
as one paragraph. Write for users, without internal numbers or names.
-->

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
