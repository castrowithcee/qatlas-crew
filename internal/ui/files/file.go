package files

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/highlight/code"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// File shows one file, to read and to edit, in a tab of its own.
type File struct {
	base
	syntax     *code.Highlighter
	parts      colorParts
	life       context.Context // of the area, which every coloring ends with
	end        context.CancelFunc
	root, path string
	space      state.ID // of the tab, or its worktree group, "" in the Files window

	doc    *document
	buf    *buffer      // of the editor, also after it has closed until its draft is dropped
	kept   bool         // the server has a draft that is in no editor
	looked bool         // it was asked for one since the file came on the screen
	wanted *ui.FileSpot // where the user opened it, not yet taken

	blame *blaming  // nil while only the text shows
	rows  blameRows // of the last drawing

	// Markdown remembers how the user last looked at Markdown.
	Markdown MarkdownChoice

	textWidth, textHeight int // of the text in the last drawing

	opening bool // the editor is on the way
	mayAsk  bool // the user has just opened it, so sudo may be asked for
}

// NewFile returns the area of the file path below root.
func NewFile(c *client.Client, root, path string) *File {
	f := &File{base: newBase(c), syntax: code.New(), root: root, path: path, doc: &document{}, Markdown: &ownChoice{}}
	f.parts = f.syntax.Parts
	f.life, f.end = context.WithCancel(context.Background())
	f.base.area = f
	return f
}

func (f *File) at() api.FilesAt { return api.FilesAt{Root: f.root, Path: f.path} }

// Close implements ui.Closer.
func (f *File) Close() tea.Cmd {
	f.end()
	return nil
}

// Editing implements ui.FileShower.
func (f *File) Editing() bool { return f.buf != nil && !f.buf.closed }

// ShowFile implements ui.FileShower.
func (f *File) ShowFile(s ui.FileSpot) { f.wanted = &s }

// Update implements ui.Area.
func (f *File) Update(msg tea.Msg) (cmd tea.Cmd, done bool) {
	switch msg := msg.(type) {
	case ui.AreaShown:
		f.show(msg)
	case ui.AreaHidden:
		f.hide()
		f.storeDraft()
	case tickMsg:
		if f.ticks(msg) {
			f.lookAgain()
			f.follow(f.beats%blameRefresh == 0)
		}
	case tea.KeyPressMsg:
		done = f.key(msg)
	case tea.PasteMsg:
		f.paste(msg.Content)
	case ui.Gesture:
		f.gesture(msg)
	case ui.ActionMsg:
		f.do(msg.ID)
	default:
		f.answered(msg)
	}
	f.syncMarkdown()
	f.recolor()
	return f.flush(), done
}

// answered takes the answers of its own commands and the choices of the user.
func (f *File) answered(msg tea.Msg) {
	switch msg := msg.(type) {
	case blameMsg:
		f.chosen(msg)
	case draftMsg:
		f.draftDue(msg)
	case editHereMsg:
		f.load(msg.doc)
	case restoreMsg:
		f.restore(msg)
	case closeMsg:
		if msg.save {
			f.save(msg.b, true)
		} else {
			f.discard(msg.b)
		}
	case conflictMsg:
		f.answer(msg)
	case secretMsg:
		f.insertSecret(msg)
	case fillMsg:
		f.fill(msg)
	case editCopyMsg:
		f.copyEdited(msg.b)
	default:
		f.handled(msg)
	}
}

// handled gives msg to the view or editor it is for.
func (f *File) handled(msg tea.Msg) {
	if md := f.doc.md; md != nil && md.Handle(msg) {
		return
	}
	for _, d := range f.docs() {
		if d.view != nil && d.view.Handle(msg) {
			return
		}
	}
	if f.buf != nil {
		f.buf.editor.Handle(msg)
	}
}

func (f *File) show(msg ui.AreaShown) {
	f.storeDraft()
	f.appear()
	f.space = msg.Place
	f.looked = false
	f.take()
	f.lookAgain()
	f.follow(true)
}

// take goes to where the user opened the file.
func (f *File) take() {
	s := f.wanted
	if s == nil {
		return
	}
	f.wanted, f.mayAsk = nil, true
	if s.Blame && !f.Editing() {
		f.startBlame()
	}
	switch {
	case f.Editing():
		if s.Line > 0 {
			f.buf.compare = nil
			goToLine(f.buf.editor, s.Line)
		}
	case s.Line > 0: // in a new view, where nothing is searched for yet
		f.doc.drop()
		f.doc = &document{line: s.Line, query: s.Query, edit: s.Edit}
	case s.Edit && f.doc.view != nil:
		f.startEdit()
	default:
		f.doc.edit = s.Edit
	}
}

// lookAgain asks what the file holds now.
func (f *File) lookAgain() {
	if f.Editing() {
		f.watch(f.buf)
	} else {
		f.read()
	}
}

// key takes a key and reports that the area is done with the keyboard.
func (f *File) key(msg tea.KeyPressMsg) (done bool) {
	defer f.takeCopy()
	switch {
	case msg.Keystroke() == "ctrl+v" && f.searching():
		f.host.Paste()
	case f.Editing():
		f.editKey(f.buf, msg)
	default:
		return f.viewKey(msg)
	}
	return false
}

// searching reports that the text to search for in the shown file is typed.
func (f *File) searching() bool {
	v := f.reader()
	return !f.Editing() && v != nil && v.Input() == tui.InputText
}

func (f *File) viewKey(msg tea.KeyPressMsg) (done bool) {
	v := f.reader()
	defer f.tookLink(false) // Enter does not follow a link
	switch {
	case v != nil && msg.Keystroke() == "ctrl+f" && !f.searching():
		v.Act(tui.ActionSearch)
	case v != nil && v.Update(msg):
	case f.keys.Is(msg, tui.ActionEdit, tui.InputNavigation):
		if !f.older() {
			f.startEdit()
		}
	case f.keys.Is(msg, tui.ActionBack, tui.InputNavigation):
		return !f.leaveBlame()
	case msg.String() == barCopyPath:
		f.withPath(false)
	case msg.String() == barInsertPath:
		f.withPath(true)
	case msg.String() == barUseSudo && f.needsSudo():
		f.openWithSudo(f.doc)
	}
	return false
}

func (f *File) paste(text string) {
	switch {
	case f.Editing():
		f.editPaste(f.buf, text)
	case f.searching():
		f.reader().Paste(text)
	}
}

func (f *File) gesture(g ui.Gesture) {
	switch {
	case g.Kind == ui.WheelStep && !g.Sideways:
		f.wheel(g.Steps)
	case f.grip.Own(f.bars, g, g.LX, g.LY) || f.grip.Kit(f.targets, g, g.LX, g.LY):
	case f.clicked(g) != "":
		if key := f.clicked(g); !f.do(key) {
			f.key(look.Press(key))
		}
	case f.blameGesture(g):
	case f.selects(g):
	case f.Editing():
		f.editGesture(f.buf, g)
	case (g.Kind == ui.Click || g.Kind == ui.DoubleClick) && g.Button == ui.Left && f.reader() != nil:
		r := f.mouseMap().Handle(tea.MouseClickMsg{Button: tea.MouseLeft, X: g.LX, Y: g.LY})
		r.Double = g.Kind == ui.DoubleClick // the map is new for each click and knows none
		f.reader().Click(r)
		f.tookLink(g.Mods&api.ModCtrl != 0)
	}
}

func (f *File) wheel(steps int) {
	switch {
	case f.Editing() && f.buf.compare != nil:
		f.buf.compare.scroll(steps)
	case f.Editing():
		f.buf.editor.Wheel(steps)
	case f.reader() != nil:
		f.reader().Wheel(steps)
	}
}

// View implements ui.Area.
func (f *File) View(width, height int, focused bool) (string, *tea.Cursor) {
	f.width, f.height, f.bars = width, height, nil
	f.styles = look.Styles() // the theme may have changed
	foot, footTargets := f.foot(width, f.footButtons())
	g := &page{width: width, height: max(height-len(foot), 0)}
	buttons := f.headButtons()
	if f.Editing() && height < leastRuled {
		buttons = nil // the text needs the row, the menu and the list of actions still have them
	}
	f.headed(g, buttons, func(room int) (string, []tui.Target) { return f.head(room), nil })
	f.rows = blameRows{}
	if f.Editing() {
		f.viewEdit(g, f.buf, focused)
	} else {
		f.viewText(g, f.shownDoc())
	}
	lines, targets := look.Dock(g.lines, g.targets, height, foot, footTargets)
	f.targets, f.drawn = targets, f.buttons()
	return strings.Join(lines, "\n"), nil
}

func (f *File) viewText(g *page, d *document) {
	f.textNotes(g, d)
	switch {
	case d.message != "":
		g.text(f.styles, tui.StyleHint, d.message)
	case d.view == nil:
		g.text(f.styles, tui.StyleHint, "Loading…")
	case f.blame != nil:
		f.viewBlame(g, d, f.iconStyles())
	default:
		f.textWidth, f.textHeight = g.width, g.room()
		styles, v := f.iconStyles(), f.reader()
		out, targets := v.View(styles, g.width, g.room())
		if d.md != nil && f.jumpMarkdown(d) || d.md == nil && d.jump() {
			out, targets = v.View(styles, g.width, g.room())
		}
		g.body(look.Restyle(out, targets), targets)
	}
}

// textNotes says what the reader should know of the text.
func (f *File) textNotes(g *page, d *document) {
	if d.content.ReadOnly {
		g.text(f.styles, tui.StyleHint, "Read only: the file is in an archive.")
	}
	if d.owner != "" {
		g.text(f.styles, tui.StyleWarn, "Belongs to "+d.owner+".")
	}
	if f.kept {
		g.text(f.styles, tui.StyleWarn, `Unsaved changes are kept as a draft. "Edit" goes on with them.`)
	}
	if d.note != "" {
		g.text(f.styles, tui.StyleHint, d.note)
	}
	if f.blame != nil && d.message == "" {
		f.blameNote(g)
	}
	if d.message == "" && d.view != nil && (d.md == nil || f.blame != nil) {
		f.colorNote(g, d.view.HighlightError())
	}
}

// head names the file, and which version of it shows.
func (f *File) head(room int) string {
	v := f.version()
	if v == nil || v.commit == "" {
		return f.title(f.path, room)
	}
	commit := "before " + v.after[:min(len(v.after), blameID)]
	title := f.title(v.name, max(room-len(commit)-look.HeadGap, 0))
	return title + strings.Repeat(" ", look.HeadGap) + f.styles.Render(tui.StyleWarn, f.styles.Truncate(commit, room))
}

// leaveBlame goes back by one step, and reports whether there was one.
func (f *File) leaveBlame() bool {
	switch {
	case f.blame == nil:
		return false
	case f.loading():
		f.stopBlame()
	case f.older():
		f.newer()
	default:
		f.endBlame()
	}
	return true
}
