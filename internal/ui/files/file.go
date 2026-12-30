package files

import (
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
	root, path string
	space      state.ID // of the tab, or its worktree group

	doc    *document
	buf    *buffer      // of the editor, also after it has closed until its draft is dropped
	kept   bool         // the server has a draft that is in no editor
	looked bool         // it was asked for one since the file came on the screen
	wanted *ui.FileSpot // where the user opened it, not yet taken

	opening bool // the editor is on the way
	mayAsk  bool // the user has just opened it, so sudo may be asked for
}

// NewFile returns the area of the file path below root.
func NewFile(c *client.Client, root, path string) *File {
	f := &File{base: newBase(c), syntax: code.New(), root: root, path: path, doc: &document{}}
	f.base.area = f
	return f
}

func (f *File) at() api.FilesAt { return api.FilesAt{Root: f.root, Path: f.path} }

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
	if f.Editing() {
		if recolor := f.buf.editor.Recolor(); recolor != nil {
			f.cmds = append(f.cmds, recolor)
		}
	}
	return f.flush(), done
}

// answered takes the answers of its own commands and the choices of the user.
func (f *File) answered(msg tea.Msg) {
	switch msg := msg.(type) {
	case highlightedMsg:
		f.highlighted(msg)
	case draftMsg:
		f.draftDue(msg)
	case sudoAnswerMsg:
		f.answerSudo(msg)
	case sudoCancelMsg:
		f.cancelSudo(msg.u)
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
		if f.buf == msg.b {
			res, _ := msg.b.editor.Update(look.Press(keyCopy))
			f.editResult(msg.b, res)
		}
	default:
		if f.buf != nil {
			f.buf.editor.Handle(msg)
		}
	}
}

func (f *File) show(msg ui.AreaShown) {
	f.storeDraft()
	f.appear()
	f.space = msg.Place
	f.looked = false
	f.take()
	f.lookAgain()
}

// take goes to where the user opened the file.
func (f *File) take() {
	s := f.wanted
	if s == nil {
		return
	}
	f.wanted, f.mayAsk = nil, true
	switch {
	case f.Editing():
		if s.Line > 0 {
			f.buf.compare = nil
			goToLine(f.buf.editor, s.Line)
		}
	case s.Line > 0: // in a new view, where nothing is searched for yet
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
	case msg.String() == keyEndSudo && f.sudoOpen():
		f.stopSudo()
	case f.Editing():
		f.editKey(f.buf, msg)
	default:
		return f.viewKey(msg)
	}
	return false
}

// searching reports that the text to search for in the shown file is typed.
func (f *File) searching() bool {
	return !f.Editing() && f.doc.view != nil && f.doc.view.Input() == tui.InputText
}

func (f *File) viewKey(msg tea.KeyPressMsg) (done bool) {
	v := f.doc.view
	switch {
	case v != nil && msg.Keystroke() == "ctrl+f" && !f.searching():
		v.Act(tui.ActionSearch)
	case v != nil && v.Update(msg):
	case f.keys.Is(msg, tui.ActionEdit, tui.InputNavigation):
		f.startEdit()
	case f.keys.Is(msg, tui.ActionBack, tui.InputNavigation):
		return true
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
		f.doc.view.Paste(text)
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
	case f.selects(g):
	case f.Editing():
		f.editGesture(f.buf, g)
	case (g.Kind == ui.Click || g.Kind == ui.DoubleClick) && g.Button == ui.Left && f.doc.view != nil:
		r := f.mouseMap().Handle(tea.MouseClickMsg{Button: tea.MouseLeft, X: g.LX, Y: g.LY})
		r.Double = g.Kind == ui.DoubleClick // the map is new for each click and knows none
		f.doc.view.Click(r)
	}
}

func (f *File) wheel(steps int) {
	switch {
	case f.Editing() && f.buf.compare != nil:
		f.buf.compare.scroll(steps)
	case f.Editing():
		f.buf.editor.Wheel(steps)
	case f.doc.view != nil:
		f.doc.view.Wheel(steps)
	}
}

// View implements ui.Area.
func (f *File) View(width, height int, focused bool) (string, *tea.Cursor) {
	f.width, f.height, f.bars = width, height, nil
	f.styles = look.Styles() // the theme may have changed
	foot, footTargets := f.foot(width, f.footButtons())
	g := &page{width: width, height: max(height-len(foot), 0)}
	head := f.headButtons()
	if f.Editing() && height < leastRuled {
		head = nil // the text needs the row, the menu and the list of actions still have them
	}
	f.headed(g, head, func(room int) (string, []tui.Target) { return f.title(f.path, room), nil })
	if f.Editing() {
		f.viewEdit(g, f.buf, focused)
	} else {
		f.viewText(g, f.doc)
	}
	lines, targets := look.Dock(g.lines, g.targets, height, foot, footTargets)
	f.targets, f.drawn = targets, f.buttons()
	return strings.Join(lines, "\n"), nil
}

func (f *File) viewText(g *page, d *document) {
	if d.owner != "" {
		g.text(f.styles, tui.StyleWarn, "Belongs to "+d.owner+".")
	}
	if f.kept {
		g.text(f.styles, tui.StyleWarn, `Unsaved changes are kept as a draft. "Edit" goes on with them.`)
	}
	if d.note != "" {
		g.text(f.styles, tui.StyleHint, d.note)
	}
	switch {
	case d.message != "":
		g.text(f.styles, tui.StyleHint, d.message)
	case d.view == nil:
		g.text(f.styles, tui.StyleHint, "Loading…")
	default:
		styles := f.iconStyles()
		out, targets := d.view.View(styles, g.width, g.room())
		if d.jump() {
			out, targets = d.view.View(styles, g.width, g.room())
		}
		g.body(look.Restyle(out, targets), targets)
	}
}
