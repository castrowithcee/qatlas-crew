package ui

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// settingsSection is a part of the settings page. A section with content of its own gives its own items, the
// others list rows of settings.
type settingsSection struct {
	name  string
	items func(m *Model, p *settingsPage) []settingsItem
	// load asks for what the section shows that is not in the settings file, nil for none. The search does not list
	// the items of such a section.
	load func(m *Model, p *settingsPage)
	// find are words for what the section has of its own, besides its rows: the search then offers to open it.
	find string
}

// settingsItem is one thing of a section with what can be clicked in it.
type settingsItem struct {
	key         string // of the setting whose value is typed, "" for none
	label, hint string
	mark        span   // before the label
	state       string // follows the label
	controls    []settingsControl
	head        bool // a title over what follows
}

type settingsControl struct {
	label   string
	on      bool // the main action, or a switch that is on
	kind    controlKind
	key     string          // of the setting, for a list
	choices []settingChoice // of a list
	run     func(m *Model, p *settingsPage)
	tip     string // instead of the usual tooltip
	muted   bool   // a value that is taken from the level above
	unit    string // of a number, shown behind its field as wide as it is
}

type controlKind int

const (
	actionControl controlKind = iota
	switchControl             // on and off with one click
	listControl               // a field that opens a list
	valueControl              // a field that is typed into
)

// settingRow is a setting with a simple value. Without choices it is typed.
type settingRow struct {
	key, label, hint string // {columns} in the hint is the width of the terminal
	choices          []settingChoice
}

type settingChoice struct {
	label string
	value any
}

var onOff = []settingChoice{{"on", true}, {"off", false}}

const sectionIntegrations = "Integrations"

var settingsSections = []settingsSection{
	{name: "Appearance", items: settingRows(
		settingRow{"theme", "Theme", "auto follows light and dark of the terminal", themeChoices()},
		settingRow{"terminal_colors", "Terminal colors",
			"Colors a program sets itself stay as they are. " +
				"A background picture or transparency of your terminal shows only with the second",
			[]settingChoice{{"like the theme", config.ColorsTheme}, {"like your terminal", config.ColorsTerminal}}},
		settingRow{"status_line", "Status line", "Branch, changes and push state of the folder you work in", onOff},
		settingRow{"narrow_width", "Widest narrow view", "Columns. This terminal is {columns} columns wide", nil},
		settingRow{"tooltips", "Tooltips", "What a button does, when the pointer rests on it", onOff},
		settingRow{"redraw_on_focus_gained", "Redraw on focus", "When the terminal gets the focus back", onOff},
		settingRow{"window_title", "Window title", "Empty leaves the title of the terminal alone", nil},
		settingRow{"icons", "Icons", "auto: pictures where the terminal draws them, else symbols. Nerd Font needs that font",
			[]settingChoice{{"auto", config.IconsAuto}, {"Nerd Font", config.IconsNerdFont}, {"symbols", config.IconsSymbols}}},
	)},
	{name: sectionSidebar, items: settingRows(
		settingRow{"sidebar_content", "Content", "tabs: one list at full height. stacked: spaces above agents",
			[]settingChoice{{"tabs", config.SidebarTabs}, {"stacked", config.SidebarStacked}}},
		settingRow{"sidebar_when_hidden", "When collapsed", "The button to expand it stays in the tab row",
			[]settingChoice{{"narrow strip", config.SidebarStrip}, {"gone", config.SidebarGone}}},
		settingRow{"sidebar_width", "Width", "Columns, until you drag the edge", nil},
		settingRow{"sidebar_min_width", "Least width", "Columns", nil},
		settingRow{"sidebar_max_width", "Greatest width", "Columns", nil},
		settingRow{"sidebar_start_collapsed", "Start collapsed", "At the next start, until you collapse or expand it yourself", onOff},
		settingRow{"status_indicators", "Status of agents", "symbols: × blocked, ◐ working, ✓ done, ○ idle",
			[]settingChoice{{"dots", config.IndicatorDots}, {"symbols", config.IndicatorSymbols}}},
		settingRow{"prompt_new_workspace_name", "Ask for a space name", "After its folder is picked", onOff},
	)},
	{name: "Tabs", items: settingRows(
		settingRow{"tab_ask_name", "Ask for a name", "The number is filled in, enter takes it", onOff},
		settingRow{"confirm_close", "Ask before closing", "never: spaces close at once too",
			[]settingChoice{{"when a program runs", config.ConfirmRunning}, {"always", config.ConfirmAlways},
				{"never", config.ConfirmNever}}},
		settingRow{"tab_close_sign", "Close sign ×", "The menu of the tab always has Close",
			[]settingChoice{{"active tab", config.CloseSignActive}, {"every tab", config.CloseSignEvery},
				{"none", config.CloseSignNone}}},
		settingRow{"tab_min_width", "Least width", "Columns", []settingChoice{{"4", 4}, {"8", 8}, {"12", 12}}},
		settingRow{"close_ends_leftovers", "End leftover processes",
			"When a terminal closes, without asking. Known services such as tmux stay", onOff},
	)},
	{name: "Panes", items: settingRows(
		settingRow{"pane_borders", "Borders", "always: around every pane, with its name",
			[]settingChoice{{"off", config.BordersOff}, {"always", config.BordersAlways}}},
		settingRow{"pane_scrollbars", "Scrollbars", "off: programs get their column too", onOff},
		settingRow{"show_agent_labels_on_pane_borders", "Agent name on borders", "With its folder, unless the pane has a name. off: the title of the program", onOff},
	)},
	{name: "Mouse", items: settingRows(
		settingRow{"mouse_capture", "Use the mouse", "off: only programs that ask for it get the mouse", onOff},
		settingRow{"copy_on_select", "Copy on select", "off: ctrl+c copies the selection", onOff},
		settingRow{"mouse_scroll_lines", "Lines per wheel step", "In the output of a pane", nil},
		settingRow{"right_click_passthrough_modifier", "Right click to the program",
			"Keys held with it: ctrl, alt, super, meta, hyper. Empty for none", nil},
	)},
	{name: "Terminal", items: settingRows(
		settingRow{"scrollback_lines", "Lines kept per pane", "For new panes", nil},
		settingRow{"terminal_images", "Images of programs", "For new panes", onOff},
		settingRow{"save_contents", "Save what panes show", "On disk, for after a restart. Can hold secrets", onOff},
		settingRow{"restart_programs", "Start programs again", "Full screen ones, after a restart of the machine", onOff},
		settingRow{"resume_agents", "Resume agents", "Their last conversation, after a restart of the machine", onOff},
		settingRow{"resume_agents_delay_ms", "Pause between agents", "Milliseconds, 0 for none", nil},
		settingRow{"allow_nested", "Open qcrew inside its own panes", "Off: a second qcrew in a pane is refused", onOff},
		settingRow{"default_shell", "Shell", "For new panes. Empty takes that of the system", nil},
		settingRow{"shell_mode", "Login shell", "auto: on macOS only", []settingChoice{{"auto", config.ShellAuto},
			{"login", config.ShellLogin}, {"non-login", config.ShellNonLogin}}},
		settingRow{"new_cwd", "New panes start in", "follow, home, current or a folder", nil},
		settingRow{"terminal_temp_folder", "Own temp folder", "For new panes. Removed when the pane is closed", onOff},
		settingRow{"host_cursor", "Cursor", "auto draws it on Windows and WSL, else the terminal's cursor shows",
			[]settingChoice{{"auto", config.CursorAuto}, {"native", config.CursorNative}, {"drawn", config.CursorDrawn}}},
		settingRow{"image_paste_key", "Key that pastes an image", "To other machines. Empty for none", nil},
		settingRow{"ssh_options", "Own options for ssh", "Shared connection and keepalives to other machines", onOff},
		settingRow{sshProgramKey, "ssh program", "Started for every connection to other machines", nil},
	)},
	{name: sectionMachines, items: machineItems, load: func(*Model, *settingsPage) {},
		find: "ssh remote computer host server"}, // nothing of it is in the settings file
	{name: sectionIntegrations, items: integrationItems, load: (*Model).loadIntegrationSection,
		find: "agents hook claude codex install"},
	{name: sectionSentinel, items: sentinelItems, load: (*Model).loadSentinel,
		find: "protect dangerous commands secrets node hook agents"},
	{name: "Prompt editor", items: settingRows(
		settingRow{"prompt_key", "Key", "With ctrl or alt, or f1 to f12. Empty for none", nil},
		settingRow{"prompt_layout", "Opens", "Where you last put the editor. The narrow view has the line or the whole screen", promptLayouts()},
		settingRow{"prompt_always_open", "Always open", "A line under every agent, without the agent's / and @ lists. enter starts a new line, ctrl+enter sends", onOff},
	)},
	// Its rows are the actions, which the list of actions has already: found by its words only.
	{name: sectionKeys, items: keyItems, load: func(*Model, *settingsPage) {},
		find: "shortcut key binding prefix prompt editor"},
	{name: sectionSnippets, find: "repository team token sync commands", items: func(m *Model, p *settingsPage) []settingsItem {
		run := settingRow{"snippet_run", "Run button", "Off: a snippet is only put in, you send it yourself", onOff}
		return append(m.syncItems(), settingRows(run)(m, p)...)
	}},
	{name: "Files", items: settingRows(
		settingRow{"file_editor", "Edit with", "What a double click on a file opens. $EDITOR runs in a tab of its own",
			[]settingChoice{{"builtin", config.EditorBuiltin}, {"$EDITOR", config.EditorExternal}}},
		settingRow{"worktree_directory", "Folder for new worktrees", "Absolute, or starting with ~", nil},
		settingRow{"sudo_keep", "Sudo stays open", "After you gave the password for a file that needs sudo",
			[]settingChoice{{"each time", config.SudoOnce}, {"5 minutes", config.SudoFiveMinutes},
				{"15 minutes", config.SudoFifteenMinutes}, {"until disconnect", config.SudoConnection}}},
		settingRow{"sudo_ask_shared", "Ask before sudo in shared folders", "Others who may write there could lead it elsewhere", onOff},
		settingRow{"preview_port", "Port for previews", "On this machine. 0: a free one, or 8765 where no browser can be reached", nil},
		settingRow{"files_show_hidden", "Hidden entries", "Those whose name starts with a dot", onOff},
		settingRow{"files_show_git", ".git", "Shows only while hidden entries do", onOff},
	)},
	{name: largeName, items: limitItems, load: (*Model).loadLimits,
		find: "limit lines characters tokens size long functions branches folders allowed project show tell agent"},
	{name: "Notifications", items: settingRows(
		settingRow{"notify_delivery", "Tell about waiting agents", "When an agent waits for an answer or is done", []settingChoice{{"off", config.DeliveryOff},
			{"in crew", config.DeliveryCrew}, {"terminal", config.DeliveryTerminal}, {"system", config.DeliverySystem}}},
		settingRow{"notify_delay_seconds", "Wait before telling", "Seconds an agent has to keep its status", nil},
		settingRow{"notify_position", "Where crew shows it", "The corner of the note. For the choice \"in crew\"", positions(config.TopLeft, config.TopRight,
			config.BottomLeft, config.BottomRight)},
		settingRow{"notify_sound", "Sound", "Play a short sound when an agent waits or is done", onOff},
		settingRow{"notify_copied", "Say that text was copied", "A short note that goes away by itself", onOff},
		settingRow{"notify_copied_position", "Where to say it", "The place of the note about copied text", positions(config.TopLeft, config.TopCenter,
			config.TopRight, config.BottomLeft, config.BottomCenter, config.BottomRight)},
	)},
	{name: "Updates", items: settingRows(
		settingRow{"update_check", "Look for new versions", "qcrew tells you in the menu", onOff},
		settingRow{"update_channel", "Versions", "preview also finds release candidates",
			[]settingChoice{{"stable", config.ChannelStable}, {"preview", config.ChannelPreview}}},
		settingRow{"update_auto", "Install new versions", "When qcrew starts. Your programs keep running, also on your other machines", onOff},
		settingRow{"agent_rules_update", "Fetch newer agent detection rules", "So that new versions of agents are recognized without an update of qcrew", onOff},
	)},
	{name: "Input methods", items: settingRows(
		settingRow{"reveal_hidden_cursor_for_cjk_ime", "Show hidden cursors", "Keeps input methods where the program types", onOff},
		settingRow{"switch_ascii_input_source_in_prefix", "ASCII while keys are commands", "macOS and Windows (Korean input method only)", onOff},
	)},
}

func themeChoices() []settingChoice {
	var out []settingChoice
	for _, name := range config.Themes() {
		out = append(out, settingChoice{name, name})
	}
	return out
}

func positions(list ...config.Position) []settingChoice {
	var out []settingChoice
	for _, p := range list {
		out = append(out, settingChoice{string(p), string(p)})
	}
	return out
}

func settingRows(list ...settingRow) func(*Model, *settingsPage) []settingsItem {
	return func(m *Model, p *settingsPage) []settingsItem {
		var out []settingsItem
		for _, r := range list {
			out = append(out, r.item(m, p.file.Value(r.key)))
		}
		return out
	}
}

func (r settingRow) item(m *Model, now any) settingsItem {
	it := settingsItem{label: r.label, hint: strings.ReplaceAll(r.hint, "{columns}", strconv.Itoa(m.width))}
	if r.choices == nil {
		it.key = r.key
	}
	it.controls = []settingsControl{r.control(now)}
	if r.key == sshProgramKey {
		it.controls = []settingsControl{sshProgramControl(now)}
	}
	return it
}

// switchOf is a switch that shows whether something is on.
func switchOf(on bool, run func(m *Model, p *settingsPage)) settingsControl {
	c := settingsControl{label: "○ off", on: on, kind: switchControl, run: run}
	if on {
		c.label = "● on"
	}
	return c
}

func (r settingRow) control(now any) settingsControl {
	var text string
	switch v := now.(type) {
	case bool:
		return switchOf(v, func(m *Model, p *settingsPage) { m.saveSetting(p, r.key, !v) })
	case int:
		text = strconv.Itoa(v)
	case string:
		text = v
	}
	if r.choices != nil {
		for _, c := range r.choices {
			if c.value == now {
				text = c.label
			}
		}
		return settingsControl{label: clean(text, false), kind: listControl, key: r.key, choices: r.choices,
			run: func(m *Model, p *settingsPage) { p.openList(m, r.key) }}
	}
	label := clean(text, false)
	if label == "" {
		label = "none"
	}
	return settingsControl{label: label, kind: valueControl,
		run: func(m *Model, p *settingsPage) { p.edit(m, r.key, text) }}
}

func (m *Model) openSettings() { m.openSettingsAt(0) }

func (m *Model) openSettingsAt(section int) {
	if m.side.ConfigFile == "" {
		m.show(&dialog{title: "Settings", lines: []string{"There is no settings file here."}})
		return
	}
	m.show(&settingsPage{path: m.side.ConfigFile, file: config.ReadFile(m.side.ConfigFile), section: section})
}

// saveSetting writes one setting and reads the file again. It reports whether it was written.
func (m *Model) saveSetting(p *settingsPage, key string, value any) bool {
	return m.writeSettings(p, key, func(f config.File) error { return f.Set(key, value) })
}

// writeSettings has write change the file, as saveSetting does for one setting.
func (m *Model) writeSettings(p *settingsPage, key string, write func(config.File) error) bool {
	err := write(p.file)
	p.file = config.ReadFile(p.path)
	switch {
	case errors.Is(err, config.ErrChanged):
		p.say(look.LevelWarning, "", "The file was changed meanwhile and has been read again. Nothing was written.")
	case err != nil:
		note, _, _ := strings.Cut(clean(err.Error(), false), ". Fix the value")
		p.say(look.LevelWarning, key, note)
		m.relayout()
		return false
	default:
		p.note = ""
	}
	m.applySettings(p, key)
	return err == nil
}

// applySettings has the client and the server read the file, so that it holds at once.
func (m *Model) applySettings(p *settingsPage, key string) {
	if a := m.side.Alerts; a != nil && a.Reload != nil {
		a.Reload()
		m.restyle()
	}
	m.problems = nil // the page shows them
	// The file is that of this machine, whichever shows.
	orNone(m.machines()[0].Client).Call(api.MethodConfigReload, nil, func(_ json.RawMessage, err error) {
		if err != nil {
			p.say(look.LevelCritical, "", "The server did not read the settings: "+clean(err.Error(), false))
			m.relayout()
		}
	})
	if key == "update_check" || key == "update_channel" {
		m.lookAgain()
	}
	m.relayout()
}

// settingValue is what was typed as the kind of value the setting has.
func settingValue(now any, typed string) any {
	typed = strings.TrimSpace(typed)
	if _, number := now.(int); number {
		if n, err := strconv.Atoi(typed); err == nil {
			return n
		}
	}
	return typed
}

// updateChecked is a look for a new version after the settings have changed. Unlike updateSeen it plans no
// further look.
type updateChecked struct{ version string }

func (u updateChecked) fire(m *Model) {
	m.side.Updates.newer = u.version
	m.relayout()
}

func (m *Model) lookAgain() {
	if u := m.side.Updates; u != nil && u.Newer != nil {
		m.later = append(m.later, func() tea.Msg { return updateChecked{u.Newer()} })
	}
}
