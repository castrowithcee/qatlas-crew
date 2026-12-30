package git

import tea "charm.land/bubbletea/v2"

// menuKeys are the keys that do in a view what an entry of its menu does, by what it does.
var (
	changeKeys = map[string]string{
		actionShow: "enter", actionLines: "s", actionHunk: "S", actionStage: "space", actionStageAll: "a",
		actionNoneAll: "u", actionDiscard: "delete", actionWrite: "c", actionAmend: "C", buttonNext: "n", buttonSplit: "v",
		buttonFind: "ctrl+f", buttonBranches: buttonBranches, buttonHistory: buttonHistory, buttonStashes: buttonStashes,
		buttonBack: "esc",
	}
	commitKeys  = map[string]string{actionShow: "enter", buttonNext: "n", buttonSplit: "v", buttonBack: "esc"}
	compareKeys = map[string]string{actionShow: "enter", buttonNext: "n", buttonSplit: "v", buttonBack: "esc"}
	historyKeys = map[string]string{actionCommit: "enter", buttonAllFiles: "esc", buttonCurrent: "b"}
	refKeys     = map[string]string{
		actionSwitch: "s", actionNew: "n", actionFetch: "f", actionPull: "p", actionPush: "P", actionLog: "enter",
	}
)

// menuKey is the key of the entry that sends msg, "" for none.
func menuKey(msg tea.Msg) string {
	a, ok := msg.(action)
	if !ok {
		return ""
	}
	switch v := a.view.(type) {
	case *changes:
		return changeKeys[a.do]
	case *history:
		switch {
		case v.commit != nil:
			return commitKeys[a.do]
		case a.do == buttonCurrent && v.log.path == "":
			return "esc"
		}
		return historyKeys[a.do]
	case *compare:
		return compareKeys[a.do]
	case *branches:
		return refKeys[a.do]
	}
	return ""
}
