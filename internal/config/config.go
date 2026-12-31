// Package config reads the settings file. A broken setting never stops qcrew:
// the default applies and the problem is reported with its line.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// Format is the format number a settings file must carry.
const Format = 1

// Config holds all settings.
type Config struct {
	// ScrollbackLines is the number of lines each pane keeps.
	ScrollbackLines int `yaml:"scrollback_lines"`
	// AgentRulesUpdate says whether new detection rules are fetched, and
	// AgentRulesURL from which folder.
	AgentRulesUpdate bool   `yaml:"agent_rules_update"`
	AgentRulesURL    string `yaml:"agent_rules_url"`
	// UpdateCheck says whether a client looks for a new version of qcrew.
	UpdateCheck bool `yaml:"update_check"`
	// UpdateChannel is ChannelStable or ChannelPreview, and UpdateAuto installs a new version at the start.
	UpdateChannel string `yaml:"update_channel"`
	UpdateAuto    bool   `yaml:"update_auto"`
	// AllowNested lets a client open a session inside a pane of qcrew.
	AllowNested bool `yaml:"allow_nested"`
	// SSHOptions lets qcrew add its own options to ssh for other machines: a shared connection, keepalives and
	// compression.
	SSHOptions bool `yaml:"ssh_options"`
	// SSHProgram is the ssh that reaches other machines, "" for the one in PATH.
	SSHProgram string `yaml:"ssh_program"`
	// FileEditor says who edits files: EditorBuiltin or EditorExternal.
	FileEditor string `yaml:"file_editor"`
	// PromptKey opens the prompt of an agent in a window, "" for no key.
	PromptKey string `yaml:"prompt_key"`
	// PromptLayout says where that window opens: PromptLine, PromptBelow, PromptSidebar, PromptFree or
	// PromptLarge.
	PromptLayout string `yaml:"prompt_layout"`
	// PromptAlwaysOpen keeps a line to write in under every agent.
	PromptAlwaysOpen bool `yaml:"prompt_always_open"`
	// ImagePasteKey pastes an image of the clipboard into a session on another machine, "" for no key.
	ImagePasteKey string `yaml:"image_paste_key"`
	// WorktreeDirectory is the folder new worktrees are suggested in, one folder per repository. It is absolute or
	// starts with ~.
	WorktreeDirectory string `yaml:"worktree_directory"`
	// TerminalImages says whether programs in new panes may show images.
	TerminalImages bool `yaml:"terminal_images"`
	// SaveContents says whether a server keeps what its panes show in files, for the time after a restart of the
	// machine. They may hold secrets.
	SaveContents bool `yaml:"save_contents"`
	// RestartPrograms says whether full screen programs run again after a restart of the machine.
	RestartPrograms bool `yaml:"restart_programs"`
	// Resume says what agents do after a restart of the machine.
	Resume Resume `yaml:",inline"`
	// NarrowWidth is the widest terminal that gets the single column view of the client.
	NarrowWidth int `yaml:"narrow_width"`
	// StatusLine says whether a client has a line with the stand of the focused pane at the bottom.
	StatusLine bool `yaml:"status_line"`
	// SnippetRun says whether a client offers to run a snippet at once.
	SnippetRun bool `yaml:"snippet_run"`
	Tabs       Tabs `yaml:",inline"`
	// Terminal says what a new pane starts and where.
	Terminal Terminal `yaml:",inline"`
	// Sidebar says how the sidebar of a client is built.
	Sidebar SidebarSettings `yaml:",inline"`
	// Panes says how panes are framed.
	Panes PaneSettings `yaml:",inline"`
	// Mouse says what the mouse does.
	Mouse Mouse `yaml:",inline"`
	// RedrawOnFocus draws the whole screen again when the terminal gets the focus back, as
	// ui.redraw_on_focus_gained of herdr does.
	RedrawOnFocus bool `yaml:"redraw_on_focus_gained"`
	// Tooltips explains a button under a resting mouse pointer.
	Tooltips bool `yaml:"tooltips"`
	// Theme is one of Themes.
	Theme string `yaml:"theme"`
	// TerminalColors is ColorsTheme or ColorsTerminal.
	TerminalColors string `yaml:"terminal_colors"`
	// Icons is the form of the icons: IconsAuto, IconsNerdFont or IconsSymbols.
	Icons string `yaml:"icons"`
	// WindowTitle is the format of the title of the terminal's window, see ExpandTitle. "" leaves the title alone.
	WindowTitle string `yaml:"window_title"`
	// Keys holds the "keys" and "commands" settings, nil without them. It is read only.
	Keys *Keymap `yaml:"-"`
	// Notify says how a client tells about agents that wait or have finished and about copied text.
	Notify Notify `yaml:",inline"`
	// Cursor says how a client shows the cursor and helps input methods.
	Cursor CursorSettings `yaml:",inline"`
	// Sudo says how sudo is used for files of root.
	Sudo SudoSettings `yaml:",inline"`
	// Preview says how files are shown in the browser.
	Preview PreviewSettings `yaml:",inline"`
	// Files says which entries Files shows.
	Files FileSwitches `yaml:",inline"`
}

// Keymap returns the keys in effect.
func (c Config) Keymap() *Keymap {
	if c.Keys != nil {
		return c.Keys
	}
	return DefaultKeymap()
}

// The values of file_editor. The external editor is the one of VISUAL or EDITOR, in a pane of its own.
const (
	EditorBuiltin  = "builtin"
	EditorExternal = "external"
)

// The values of prompt_layout.
const (
	PromptLine    = "line"    // one row under the pane, which grows with the text
	PromptBelow   = "below"   // under the panes, whose programs keep their size
	PromptSidebar = "sidebar" // a view of the second sidebar, where that has room
	PromptFree    = "free"    // a window over the pane, which the user moves and resizes
	PromptLarge   = "large"   // over nearly the whole screen
)

const (
	minScrollback = 100
	maxScrollback = 1_000_000

	// DefaultNarrowWidth is the default of narrow_width.
	DefaultNarrowWidth = 64
	minNarrowWidth     = 20
	maxNarrowWidth     = 200

	defaultWorktrees = "~/.qatlas/crew/worktrees/"

	defaultRulesURL = "https://raw.githubusercontent.com/castrowithcee/qatlas-crew/main/internal/agent/manifests/"
)

// Default returns the settings used when nothing else is set.
func Default() Config {
	return Config{
		ScrollbackLines: 10000, TerminalImages: true, RestartPrograms: true, Resume: DefaultResume(), SSHOptions: true, UpdateCheck: true, UpdateChannel: ChannelStable, AgentRulesUpdate: true, AgentRulesURL: defaultRulesURL, FileEditor: EditorBuiltin,
		PromptLayout: PromptLine, PromptKey: defaultPromptKey, ImagePasteKey: defaultImagePasteKey, WorktreeDirectory: defaultWorktrees, NarrowWidth: DefaultNarrowWidth, Theme: ThemeAuto, TerminalColors: ColorsTheme, Icons: IconsAuto,
		WindowTitle: defaultWindowTitle, StatusLine: true, SnippetRun: true, Tabs: DefaultTabs(), Sidebar: DefaultSidebar(),
		Terminal: DefaultTerminal(), Cursor: DefaultCursor(),
		Panes: DefaultPanes(), Mouse: DefaultMouse(), Notify: DefaultNotify(), RedrawOnFocus: true, Tooltips: true, Sudo: DefaultSudo(),
	}
}

// validWorktreeDirectory reports whether s is absolute or below the home folder.
func validWorktreeDirectory(s string) bool {
	return s == "~" || strings.HasPrefix(s, "~/") || strings.HasPrefix(s, `~\`) || filepath.IsAbs(s)
}

// validRulesURL reports whether s is an https address of a folder, without
// user, query or fragment.
func validRulesURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

// Problem is one thing wrong in the settings file. Line is 0 when the whole
// file is meant.
type Problem struct {
	File string
	Line int
	Msg  string
}

func (p Problem) Error() string {
	if p.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Msg)
	}
	return fmt.Sprintf("%s: %s", p.File, p.Msg)
}

// Parse reads settings from data. It always returns usable settings: every
// setting that is missing or wrong keeps its default, and each wrong one is
// returned as a Problem. file only names the source in messages.
func Parse(file string, data []byte) (Config, []Problem) {
	cfg, probs, _ := parse(file, data)
	return cfg, probs
}

// parse is Parse, which also reports that the file as a whole cannot be used.
func parse(file string, data []byte) (Config, []Problem, bool) {
	cfg := Default()
	name := filepath.Base(file)
	fail := func(line int, msg string) Problem { return Problem{File: name, Line: line, Msg: msg} }

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return cfg, []Problem{fail(0, err.Error()+". Fix the syntax. Defaults are in use.")}, true
	}
	if doc.Kind == 0 { // empty file
		return cfg, []Problem{fail(0, fmt.Sprintf("no settings found. Add \"format: %d\". Defaults are in use.", Format))}, true
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return cfg, []Problem{fail(root.Line, "expected a list of \"name: value\" settings. Defaults are in use.")}, true
	}

	var probs []Problem
	var bindings [2]*yaml.Node // "keys" and "commands"
	promptLine, haveFormat := 0, false
	for i := 0; i+1 < len(root.Content); i += 2 {
		k, v := root.Content[i], root.Content[i+1]
		switch k.Value {
		case "format":
			var n int
			if err := v.Decode(&n); err != nil || n != Format {
				return Default(), []Problem{fail(v.Line, fmt.Sprintf(
					"unknown format %q, this version reads format %d. The file was not changed. Update qcrew or set \"format: %d\". Defaults are in use.",
					v.Value, Format, Format))}, true
			}
			haveFormat = true
		case "keys":
			bindings[0] = v
		case "commands":
			bindings[1] = v
		default:
			if msg := cfg.set(k.Value, v); msg != "" {
				line := v.Line
				if msg == unknownSetting {
					line, msg = k.Line, fmt.Sprintf("unknown setting %q. Delete the line or check the spelling.", k.Value)
				}
				probs = append(probs, fail(line, msg))
			} else if k.Value == "prompt_key" {
				promptLine = v.Line
			}
		}
	}
	if !haveFormat {
		return Default(), []Problem{fail(0, fmt.Sprintf("missing \"format: %d\". Add it as the first line. Defaults are in use.", Format))}, true
	}
	probs = append(probs, cfg.Sidebar.checkBounds(root, fail)...)
	var km *Keymap
	km, cfg.PromptKey = buildKeymap(bindings[0], bindings[1], cfg.promptKey(promptLine), promptLine, func(line int, msg string) {
		probs = append(probs, fail(line, msg))
	})
	if bindings != [2]*yaml.Node{} {
		cfg.Keys = km
	}
	return cfg, append(probs, cfg.checkImageKey(root, fail)...), false
}

func knownEditor(name string) bool { return name == EditorBuiltin || name == EditorExternal }

func knownPromptLayout(s string) bool {
	return s == PromptLine || s == PromptBelow || s == PromptSidebar || s == PromptFree || s == PromptLarge
}

// PromptLayoutNamed is the layout a stored value stands for. "beside" is an earlier name of "sidebar".
func PromptLayoutNamed(s string) string {
	if s == "beside" {
		return PromptSidebar
	}
	return s
}

func (c *Config) setPromptLayout(name string, v *yaml.Node) string {
	var s string
	if err := v.Decode(&s); err != nil || !knownPromptLayout(PromptLayoutNamed(s)) {
		return fmt.Sprintf(`%s must be "line", "below", "sidebar", "free" or "large". Fix the value or delete the line to use %q.`,
			name, c.PromptLayout)
	}
	c.PromptLayout = PromptLayoutNamed(s)
	return ""
}

const unknownSetting = "unknown"

// set takes one setting. It returns what is wrong with it, "" for nothing; the
// setting then keeps its value.
func (c *Config) set(name string, v *yaml.Node) string {
	switch name {
	case "scrollback_lines":
		var n int
		if err := v.Decode(&n); err != nil || n < minScrollback || n > maxScrollback {
			return fmt.Sprintf("scrollback_lines must be a whole number from %d to %d. Fix the value or delete the line to use %d.",
				minScrollback, maxScrollback, c.ScrollbackLines)
		}
		c.ScrollbackLines = n
	case "agent_rules_update":
		var on bool
		if err := v.Decode(&on); err != nil {
			return "agent_rules_update must be true or false. Fix the value or delete the line to use true."
		}
		c.AgentRulesUpdate = on
	case "agent_rules_url":
		var s string
		if err := v.Decode(&s); err != nil || !validRulesURL(s) {
			return "agent_rules_url must be an https:// address of a folder. Fix the value or delete the line to use the default."
		}
		c.AgentRulesURL = s
	case "file_editor":
		var editor string
		if err := v.Decode(&editor); err != nil || !knownEditor(editor) {
			return fmt.Sprintf("file_editor must be %q or %q. Fix the value or delete the line to use %q.",
				EditorBuiltin, EditorExternal, c.FileEditor)
		}
		c.FileEditor = editor
	case "restart_programs":
		return setSwitch(name, v, &c.RestartPrograms)
	default:
		return c.setOwnKind(name, v)
	}
	return ""
}

// setOwnKind takes the settings that have a method of their own.
func (c *Config) setOwnKind(name string, v *yaml.Node) string {
	switches := map[string]*bool{
		"update_check":           &c.UpdateCheck,
		"terminal_images":        &c.TerminalImages,
		"save_contents":          &c.SaveContents,
		"allow_nested":           &c.AllowNested,
		"ssh_options":            &c.SSHOptions,
		"status_line":            &c.StatusLine,
		"snippet_run":            &c.SnippetRun,
		"prompt_always_open":     &c.PromptAlwaysOpen,
		"redraw_on_focus_gained": &c.RedrawOnFocus,
		"tooltips":               &c.Tooltips,
	}
	if to, ok := switches[name]; ok {
		return setSwitch(name, v, to)
	}
	switch name {
	case "theme":
		return c.setTheme(v)
	case "terminal_colors":
		return setOneOf(name, v, &c.TerminalColors, knownTerminalColors, `"theme" or "terminal"`)
	case "icons":
		return setOneOf(name, v, &c.Icons, knownIcons, `"auto", "nerdfont" or "symbols"`)
	case "window_title":
		return c.setWindowTitle(v)
	case "narrow_width":
		return c.setNarrowWidth(v)
	case "worktree_directory":
		return c.setWorktreeDirectory(v)
	case "ssh_program":
		return c.setSSHProgram(v)
	case "prompt_key", "image_paste_key":
		return c.setKey(name, v)
	case "prompt_layout":
		return c.setPromptLayout(name, v)
	}
	for _, set := range []func(string, *yaml.Node) string{c.Tabs.set, c.Terminal.set, c.Sidebar.set, c.Panes.set,
		c.Mouse.set, c.Cursor.set, c.Resume.set, c.Sudo.set, c.Preview.set, c.Files.set, c.setUpdate} {
		if msg := set(name, v); msg != unknownSetting {
			return msg
		}
	}
	return c.Notify.set(name, v)
}

func setSwitch(name string, v *yaml.Node, to *bool) string {
	var on bool
	if err := v.Decode(&on); err != nil {
		return fmt.Sprintf("%s must be true or false. Fix the value or delete the line to use %t.", name, *to)
	}
	*to = on
	return ""
}

func (c *Config) setNarrowWidth(v *yaml.Node) string {
	var n int
	if err := v.Decode(&n); err != nil || n < minNarrowWidth || n > maxNarrowWidth {
		return fmt.Sprintf("narrow_width must be a whole number from %d to %d. Fix the value or delete the line to use %d.",
			minNarrowWidth, maxNarrowWidth, c.NarrowWidth)
	}
	c.NarrowWidth = n
	return ""
}

func (c *Config) setWorktreeDirectory(v *yaml.Node) string {
	var s string
	if err := v.Decode(&s); err != nil || !validWorktreeDirectory(s) {
		return fmt.Sprintf("worktree_directory must be an absolute path or start with ~/, not a relative path. "+
			"Fix the value or delete the line to use %q.", c.WorktreeDirectory)
	}
	c.WorktreeDirectory = s
	return ""
}

// setSSHProgram keeps a wrong path too: whoever starts ssh then refuses it, instead of taking another one.
func (c *Config) setSSHProgram(v *yaml.Node) string {
	var s string
	err := v.Decode(&s)
	if err == nil {
		c.SSHProgram = s
		if s == "" || filepath.IsAbs(s) && len(s) <= 4096 && !strings.ContainsFunc(s, unicode.IsControl) {
			return ""
		}
	}
	return "ssh_program must be the absolute path of an ssh program. Fix the value or delete the line to use the ssh in PATH."
}

// problemsError joins problems into one error, or returns nil.
func problemsError(probs []Problem) error {
	errs := make([]error, len(probs))
	for i, p := range probs {
		errs[i] = p
	}
	return errors.Join(errs...)
}

// codec lets the kit's file store handle the settings file.
func codec(file string) (decode func([]byte) (Config, error), encode func(Config) ([]byte, error), validate func(Config) error) {
	decode = func(b []byte) (Config, error) {
		cfg, probs := Parse(file, b)
		return cfg, problemsError(probs)
	}
	encode = func(c Config) ([]byte, error) {
		return yaml.Marshal(struct {
			Format int `yaml:"format"`
			Config `yaml:",inline"`
		}{Format, c})
	}
	validate = func(c Config) error {
		if c.ScrollbackLines < minScrollback || c.ScrollbackLines > maxScrollback {
			return fmt.Errorf("scrollback_lines out of range")
		}
		if c.NarrowWidth < minNarrowWidth || c.NarrowWidth > maxNarrowWidth {
			return fmt.Errorf("narrow_width out of range")
		}
		if !validRulesURL(c.AgentRulesURL) {
			return fmt.Errorf("agent_rules_url is not an https address")
		}
		if _, ok := promptKeyName(c.PromptKey); !ok {
			return fmt.Errorf("prompt_key is not allowed")
		}
		if _, ok := promptKeyName(c.ImagePasteKey); !ok {
			return fmt.Errorf("image_paste_key is not allowed")
		}
		if !validWorktreeDirectory(c.WorktreeDirectory) {
			return fmt.Errorf("worktree_directory is relative")
		}
		if err := errors.Join(c.Tabs.validate(), c.Terminal.validate(), c.Sidebar.validate(), c.Panes.validate(),
			c.Mouse.validate(), c.Cursor.validate(), c.Notify.validate(),
			c.Resume.validate(), c.Sudo.validate(), c.Preview.validate(), c.validateColors()); err != nil {
			return err
		}
		if err := checkTitle(c.WindowTitle); err != nil {
			return fmt.Errorf("window_title %w", err)
		}
		if !knownEditor(c.FileEditor) {
			return fmt.Errorf("file_editor unknown")
		}
		if !knownChannel(c.UpdateChannel) {
			return fmt.Errorf("update_channel unknown")
		}
		if !knownPromptLayout(c.PromptLayout) {
			return fmt.Errorf("prompt_layout unknown")
		}
		return nil
	}
	return
}
