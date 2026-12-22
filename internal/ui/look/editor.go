package look

import (
	"fmt"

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
