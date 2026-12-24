<!--
What is new in each release, newest first. The program carries this file and every release publishes it.
Before a release, add a section "## vX.Y.Z" for exactly that version, or the release build fails.
Under it, "### New" and "### Fixed" hold "- " lines written for users, without internal numbers or names.
-->

## v0.2.0

### New
- Other machines: open sessions on Linux, macOS and Windows machines through SSH, keep several connected at once and see their spaces and agents in the sidebar. `qcrew` can install and update itself there, and `ctrl+v` sends an image from your clipboard.
- After a restart of the machine, full screen programs start again and agents with an integration continue their conversation. Scripts never start by themselves. What panes showed before can come back too, off by default.
- Integrations for 18 agents, Claude Code and Codex among them, tell `qcrew` which conversation runs in which pane. Install them under `Settings`, `Integrations`.
- Start, name, prompt and wait for agents by command, and a skill that lets agents control `qcrew` themselves.
- `ctrl+e` opens an editor for the prompt of every agent, not only of Claude Code and Codex.
- A settings page (`ctrl+b` `s`) with themes, and settings for messages, the mouse, panes and the sidebar.
- `Go to` (`ctrl+b` `g`) finds any space, tab, pane or agent, and navigate mode (`ctrl+b` `w`) moves between spaces and panes by key.
- Snippets (`ctrl+b` `&`) keep commands and prompts that you insert or run in a pane.
- The narrow view for phones has a large button at the bottom that leads to everything.
- Programs can show images in their panes, in terminals that support them.
- Pin spaces, move panes to other tabs and spaces, and jump back to the last pane.
- A status line shows branch and changes, and `Overview` lists many repositories to filter and sort.
- Copy mode marks and counts what a search finds, and holding Ctrl over a web link underlines it.
- Search in the list of all keys (`ctrl+b` `?`), a greeting at the first start, and what is new before and after an update.
- Commands for worktrees, layouts, notifications, settings and detection rules, completion for five shells, and a schema of the whole interface.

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
- `ctrl+e` opens an editor for the prompt of every agent, not only of Claude Code and Codex.
- A settings page (`ctrl+b` `s`) with themes, and settings for messages, the mouse, panes and the sidebar.
- `Go to` (`ctrl+b` `g`) finds any space, tab, pane or agent, and navigate mode (`ctrl+b` `w`) moves between spaces and panes by key.
- Snippets (`ctrl+b` `&`) keep commands and prompts that you insert or run in a pane.
- The narrow view for phones has a large button at the bottom that leads to everything.
- Programs can show images in their panes, in terminals that support them.
- Pin spaces, move panes to other tabs and spaces, and jump back to the last pane.
- A status line shows branch and changes, and `Overview` lists many repositories to filter and sort.
- Copy mode marks and counts what a search finds, and holding Ctrl over a web link underlines it.
- Search in the list of all keys (`ctrl+b` `?`), a greeting at the first start, and what is new before and after an update.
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
