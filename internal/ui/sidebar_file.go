package ui

import (
	"context"
	"errors"
	"os"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/secretfill"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/doctor"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const sidebarFormat = 1

// Sidebar is what a client remembers about its sidebar and its other views. The
// zero value has the default looks and is not saved.
type Sidebar struct {
	file string

	// Alerts is not saved; it travels with what else the client is started with.
	Alerts  *Alerts  `json:"-"`
	Prompts *Prompts `json:"-"`
	Updates *Updates `json:"-"`
	// Sessions are those of this machine, nil if they cannot be handled here.
	Sessions *Sessions `json:"-"`
	// Setup changes the saved machines, nil if they cannot be changed here.
	Setup *Setup `json:"-"`
	// Doctor is what the checks of the setup look at, without the terminal, nil if they cannot run here.
	Doctor func() (doctor.Deps, error) `json:"-"`
	// Extra opens another connection to the one machine of NewModel, for copying files, nil if there is no way. It asks
	// for nothing. NewMachines has those of its Manager.
	Extra func(context.Context) (*proto.Conn, error) `json:"-"`
	// Here is the machine of this client as far as its files are concerned, nil for the zero value.
	Here *Here `json:"-"`
	// Welcome is set if this may be the first start of qcrew. It returns true once, for the client that greets.
	Welcome func() bool `json:"-"`
	// Renewed says that opening the session has replaced an older server, and shows for a moment. NotRenewed says why
	// it has not, and shows until the user closes it.
	Renewed, NotRenewed string `json:"-"`
	// Renewals are the same about other machines, nil if there are none.
	Renewals *Renewals `json:"-"`
	// UndoAfter replaces the timer that ends the hint with Undo, nil for tea.Tick.
	UndoAfter func(time.Duration, func(time.Time) tea.Msg) tea.Cmd `json:"-"`
	// Narrow is the widest terminal that gets the narrow view, nil for the
	// default.
	Narrow func() int `json:"-"`
	// SnippetsDir is the folder of the sources of snippets, "" if there is
	// none. The single file beside it is taken over into the own source.
	SnippetsDir string `json:"-"`
	// Favorites is the list of the Files window that other programs share.
	Favorites Favorites `json:"-"`
	// SnippetSync says that the sources of snippets are transferred in the background.
	SnippetSync bool `json:"-"`
	// SnippetRun says whether a snippet may be run at once, nil for yes.
	SnippetRun func() bool `json:"-"`
	// StatusLine says whether the wide view has a status line, nil for yes.
	StatusLine func() bool `json:"-"`
	// Tabs are the settings of the tabs, nil for their defaults.
	Tabs func() config.Tabs `json:"-"`
	// Settings say how the sidebar is built, nil for their defaults.
	Settings func() config.SidebarSettings `json:"-"`
	// Panes are the settings of the panes, nil for their defaults. The server frames them, a client only names
	// them.
	Panes func() config.PaneSettings `json:"-"`
	// RedrawOnFocus says whether the screen is drawn again when the focus comes back, nil for yes.
	RedrawOnFocus func() bool `json:"-"`
	// Tooltips says whether buttons explain themselves under a resting pointer, nil for yes.
	Tooltips func() bool `json:"-"`
	// Mouse are the settings of the mouse, nil for their defaults.
	Mouse func() config.Mouse `json:"-"`
	// Theme returns the theme setting, nil for the default.
	Theme func() string `json:"-"`
	// TerminalColors returns the terminal_colors setting, nil for the default.
	TerminalColors func() string `json:"-"`
	// Icons returns the icons setting, nil for the default.
	Icons func() string `json:"-"`
	// Cursor returns how the cursor shows, nil for the defaults.
	Cursor func() config.CursorSettings `json:"-"`
	// WindowTitle returns the window_title setting, nil for no title.
	WindowTitle func() string `json:"-"`
	// ImagePasteKey is the image_paste_key setting, nil for none.
	ImagePasteKey func() string `json:"-"`
	// SudoKeep is the sudo_keep setting, nil for its default.
	SudoKeep func() string `json:"-"`
	// SudoAskShared is the sudo_ask_shared setting, nil for its default.
	SudoAskShared func() bool `json:"-"`
	// PreviewPort is the preview_port setting, nil for its default.
	PreviewPort func() int `json:"-"`
	// FileSwitches say which entries Files shows, nil if each list keeps its own choice.
	FileSwitches func() config.FileSwitches `json:"-"`
	// Host names the machine of the server if it is not this one.
	Host string `json:"-"`
	// Session is the name of the session this client opened, "" if it is not known.
	Session string `json:"-"`
	// ConfigFile is the settings file the settings page changes, "" for none.
	ConfigFile string `json:"-"`

	// NewSecret makes a password or key, nil for random ones.
	NewSecret func(secretfill.Options) (string, error) `json:"-"`

	// Dock is the second sidebar.
	Dock Dock `json:"dock,omitzero"`
	// Files is the Files window.
	Files filesSaved `json:"files,omitzero"`

	Width  int     `json:"width,omitempty"` // as dragged, 0 for that of the settings
	Split  float64 `json:"split,omitempty"` // the share of the spaces, 0 for the default
	Hidden bool    `json:"-"`
	// Folded is Hidden as the user last chose it, nil before that. Without it sidebar_start_collapsed decides.
	Folded *bool `json:"hidden,omitempty"`
	Urgent bool  `json:"urgent,omitempty"` // agents by urgency, not by space
	Agents bool  `json:"agents,omitempty"` // the tab of the agents, not of the spaces
	// PinOrder are the keys of the pinned spaces of all machines as the user
	// dragged them below "Pinned".
	PinOrder []state.ID `json:"pin_order,omitempty"`
	// Remembered are the pinned spaces of other machines, see notePinned.
	Remembered []rememberedSpace `json:"pinned_elsewhere,omitempty"`
	// Collapsed are the spaces that hide their worktree groups, and the collapsed headings.
	Collapsed []state.ID `json:"collapsed,omitempty"`
	// Cards shows the repositories of a space as cards, not as a table.
	Cards bool `json:"cards,omitempty"`
	// MarkdownRaw shows Markdown files as their source, not formatted.
	MarkdownRaw bool `json:"markdown_raw,omitempty"`
	// SnippetSource is the source the list of snippets shows alone, "" for all.
	SnippetSource string `json:"snippet_source,omitempty"`
	// LastAgent is the id of the agent that "New agent" started last.
	LastAgent string `json:"last_agent,omitempty"`
	// SecretKind and SecretLength are what "Generate" made last, never a value. SecretSymbols holds until the end.
	SecretKind    int  `json:"secret_kind,omitempty"`
	SecretLength  int  `json:"secret_length,omitempty"`
	SecretSymbols bool `json:"-"`
	// SnippetOfferClosed says that the list no longer offers the snippets of Qatlas.
	SnippetOfferClosed bool `json:"snippet_offer_closed,omitempty"`
}

// LoadSidebar reads what was saved in file. Changes are saved there again. The
// result is usable even with an error, which says why the file was not.
func LoadSidebar(file string) (*Sidebar, error) {
	s := &Sidebar{}
	err := store.ReadState(file, sidebarFormat, s)
	if err != nil {
		*s = Sidebar{} // it may be half read
	}
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	s.Dock.clean()
	s.Hidden = s.Folded != nil && *s.Folded
	s.file = file
	return s, err
}

// CardsView reports whether repositories show as cards.
func (s *Sidebar) CardsView() bool { return s.Cards }

// SetCardsView chooses between cards and table and remembers it.
func (s *Sidebar) SetCardsView(cards bool) {
	s.Cards = cards
	s.save()
}

// MarkdownSource reports that Markdown files show as their source.
func (s *Sidebar) MarkdownSource() bool { return s.MarkdownRaw }

// SetMarkdownSource chooses between source and formatted and remembers it.
func (s *Sidebar) SetMarkdownSource(source bool) {
	s.MarkdownRaw = source
	s.save()
}

// save ignores a failure: all that is lost is the look at the next start.
func (s *Sidebar) save() {
	if s.file != "" {
		_ = store.WriteState(s.file, sidebarFormat, s)
	}
}

func (s *Sidebar) settings() config.SidebarSettings {
	if s.Settings == nil {
		return config.DefaultSidebar()
	}
	return s.Settings()
}

func (s *Sidebar) newSecret(o secretfill.Options) (string, error) {
	if s.NewSecret == nil {
		return secretfill.Generate(o)
	}
	return s.NewSecret(o)
}

func (s *Sidebar) snippetRun() bool { return s.SnippetRun == nil || s.SnippetRun() }

func (s *Sidebar) redrawOnFocus() bool { return s.RedrawOnFocus == nil || s.RedrawOnFocus() }

func (s *Sidebar) tooltips() bool { return s.Tooltips == nil || s.Tooltips() }

func (s *Sidebar) statusLine() bool { return s.StatusLine == nil || s.StatusLine() }

// gone reports that hiding leaves nothing of the sidebar.
func (s *Sidebar) gone() bool { return s.settings().WhenHidden == config.SidebarGone }

// width is the width as the user last dragged it, else that of the settings, within their bounds.
func (s *Sidebar) width() int {
	set := s.settings()
	w := s.Width
	if w == 0 {
		w = set.Width
	}
	return min(max(w, set.MinWidth), set.MaxWidth)
}

// start hides the sidebar at the start of a client if the settings say so and the user never chose.
func (s *Sidebar) start() {
	if s.Folded == nil && s.settings().StartCollapsed {
		s.Hidden = true
	}
}

func (s *Sidebar) split() float64 {
	if s.Split == 0 {
		return splitDefault
	}
	return min(max(s.Split, splitLeast), splitMost)
}

func (s *Sidebar) toggleGroups(space state.ID) {
	if i := slices.Index(s.Collapsed, space); i >= 0 {
		s.Collapsed = slices.Delete(s.Collapsed, i, i+1)
	} else {
		s.Collapsed = append(s.Collapsed, space)
	}
}
