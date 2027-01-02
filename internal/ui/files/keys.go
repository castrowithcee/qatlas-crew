package files

import (
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The keys of the area that are not those of the kit.
const (
	keyUp        tui.ActionID = "up"
	keyDown      tui.ActionID = "down"
	keyPageUp    tui.ActionID = "pageup"
	keyPageDown  tui.ActionID = "pagedown"
	keyFirst     tui.ActionID = "first"
	keyLast      tui.ActionID = "last"
	keyLeft      tui.ActionID = "left"
	keyRight     tui.ActionID = "right"
	keyEnter     tui.ActionID = "enter"
	keyToggle    tui.ActionID = "toggle"
	keySort      tui.ActionID = "sort"
	keyReverse   tui.ActionID = "reverse"
	keyDirsFirst tui.ActionID = "folders"
	keyHidden    tui.ActionID = "hidden"
	keyColumns   tui.ActionID = "columns"
	keyGit       tui.ActionID = "files.git" // of the control for .git, which has no key
	keyNewFolder tui.ActionID = "files.newfolder"
	// Files reads the folder again on its own.
	keyReload tui.ActionID = "reload"
	// The browser brings a mark out of sight back for an action it leaves to the application. Nobody has this key.
	keyReveal tui.ActionID = "files.reveal"
	// The browser wants keys for its ranges, which Files does not offer: nobody has these, nor that of keyReload.
	keyRange    tui.ActionID = "range"
	keyUnselect tui.ActionID = "unselect"
)

const (
	textColumnMatch tui.TextID = "files.match"
	textColumnText  tui.TextID = "files.text"
	textNoMatch     tui.TextID = "files.nomatch"
)

func keymap() *tui.Keymap {
	var actions []tui.Action
	pick := func(from []tui.Action, ids ...tui.ActionID) {
		for _, a := range from {
			if slices.Contains(ids, a.ID) {
				actions = append(actions, a)
			}
		}
	}
	pick(tui.StandardActions(), tui.ActionBack, tui.ActionSearch, tui.ActionEdit, tui.ActionNew,
		tui.ActionRename, tui.ActionDelete, tui.ActionMenu)
	pick(tui.TextViewActions(), tui.ActionTextNumbers)
	pick(tui.LogViewActions(), tui.ActionLogNextMatch, tui.ActionLogPrevMatch, tui.ActionLogWrap)
	pick(tui.MarkdownViewActions(), tui.ActionMarkdownNextLink, tui.ActionMarkdownPrevLink)
	for _, k := range []struct {
		id  tui.ActionID
		key string
	}{
		{keyUp, "up"}, {keyDown, "down"}, {keyPageUp, "pgup"}, {keyPageDown, "pgdown"}, {keyFirst, "home"},
		{keyLast, "end"}, {keyLeft, "left"}, {keyRight, "right"}, {keyEnter, "enter"}, {keyToggle, "space"},
		{keySort, "s"}, {keyReverse, "S"}, {keyDirsFirst, "o"}, {keyHidden, "."}, {keyColumns, "v"},
		{keyNewFolder, "N"}, {keyRange, "f19"}, {keyUnselect, "f20"}, {keyReload, "f21"},
		{keyReveal, "f18"},
	} {
		actions = append(actions, tui.Action{ID: k.id, Level: tui.LevelLetter, DefaultKeys: []string{k.key}, Help: tui.TextKeyEnter})
	}
	m, err := tui.NewKeymap(actions, tui.CharsetUnicode)
	if err != nil {
		panic(fmt.Sprintf("the keys of the files area: %v", err))
	}
	return m
}

// plainTexts replaces texts of the kit that name keys or use semicolons.
var plainTexts = map[tui.TextID]string{
	tui.TextFileAllHidden:      "Only hidden entries here.",
	tui.TextListNoMatch:        "No entry matches %[1]q.",
	tui.TextFileSearchEntries:  "Stopped after %d entries, more may exist.",
	tui.TextFileSearchTime:     "Stopped after %d seconds, more may exist.",
	tui.TextFileSearchStopped:  "The search stopped early, more may exist.",
	tui.TextFileSearchCanceled: "The search was canceled, more may exist.",
}

type translator struct{ tui.Translator }

func (t translator) Lookup(id tui.TextID, args ...any) string {
	s, ok := plainTexts[id]
	if !ok {
		return t.Translator.Lookup(id, args...)
	}
	if id == tui.TextFileAllHidden {
		return s
	}
	return fmt.Sprintf(s, args...)
}

func wording(keys *tui.Keymap) tui.Translator {
	t, err := tui.NewTranslator(i18n.English, i18n.Catalogs[tui.TextID]{i18n.English: {
		textColumnMatch: "Match", textColumnText: "Text", textNoMatch: "No match.",
	}}, keys)
	if err != nil {
		panic(fmt.Sprintf("the texts of the files area: %v", err))
	}
	return translator{t}
}
