package look

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	keyIndent  tui.ActionID = "editor.indent"
	keyOutdent tui.ActionID = "editor.outdent"
)

// EditorKeys is the table of the keys of an editor. It is a table of its own,
// which may bind what the rest of a window does otherwise.
func EditorKeys() (*tui.Keymap, tui.EditorKeys) {
	actions := tui.EditorActions()
	for _, a := range tui.StandardActions() {
		if a.ID == tui.ActionBack {
			actions = append(actions, a)
		}
	}
	for _, k := range []struct {
		id    tui.ActionID
		key   string
		label tui.TextID
	}{
		{keyIndent, "tab", tui.TextEditorIndent},
		{keyOutdent, "shift+tab", tui.TextEditorOutdent},
	} {
		actions = append(actions, tui.Action{ID: k.id, Level: tui.LevelCtrl, DefaultKeys: []string{k.key}, Help: k.label})
	}
	m, err := tui.NewKeymap(actions, tui.CharsetUnicode)
	if err != nil {
		panic(fmt.Sprintf("the keys of the editor: %v", err))
	}
	return m, tui.EditorKeys{
		Undo: tui.ActionEditorUndo, Redo: tui.ActionEditorRedo, Copy: tui.ActionEditorCopy,
		Cut: tui.ActionEditorCut, SelectAll: tui.ActionEditorSelectAll, Indent: keyIndent, Outdent: keyOutdent,
		Wrap: tui.ActionEditorWrap, Numbers: tui.ActionEditorNumbers, Find: tui.ActionEditorFind,
		Back: tui.ActionBack, NextMatch: tui.ActionEditorNextMatch, PrevMatch: tui.ActionEditorPrevMatch,
		MatchCase: tui.ActionEditorMatchCase, Regexp: tui.ActionEditorRegexp,
		InSelection: tui.ActionEditorInSelection, Replace: tui.ActionEditorReplace,
		ReplaceAll: tui.ActionEditorReplaceAll,
	}
}

// EditorKey gives a key to an editor made with EditorKeys. The keys of desktop
// apps that the table of the kit cannot hold come first. paste asks for the text
// of the clipboard, which only the frame can read.
func EditorKey(e *tui.Editor, msg tea.KeyPressMsg) (res tui.EditorResult, handled, paste bool) {
	switch msg.Keystroke() {
	case "ctrl+c":
		res, _ = e.Act(tui.ActionEditorCopy)
		return res, true, false
	case "ctrl+a":
		// In a field of the search it would select the text behind the field.
		if slices.ContainsFunc(e.Hints(), func(h tui.Hint) bool { return h.Action == tui.ActionEditorSelectAll }) {
			res, handled = e.Act(tui.ActionEditorSelectAll)
			return res, handled, false
		}
	case "ctrl+v":
		return res, true, true
	}
	res, handled = e.Update(msg)
	return res, handled, false
}
