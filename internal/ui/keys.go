package ui

import (
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

var keyCodes = map[rune]api.KeyCode{
	tea.KeyEnter: api.KeyEnter, tea.KeyTab: api.KeyTab, tea.KeyBackspace: api.KeyBackspace,
	tea.KeyEscape: api.KeyEscape, tea.KeyUp: api.KeyUp, tea.KeyDown: api.KeyDown, tea.KeyLeft: api.KeyLeft,
	tea.KeyRight: api.KeyRight, tea.KeyHome: api.KeyHome, tea.KeyEnd: api.KeyEnd, tea.KeyFind: api.KeyHome,
	tea.KeySelect: api.KeyEnd, tea.KeyPgUp: api.KeyPageUp, tea.KeyPgDown: api.KeyPageDown,
	tea.KeyInsert: api.KeyInsert, tea.KeyDelete: api.KeyDelete, tea.KeyBegin: api.KeyKeypadBegin,

	tea.KeyKpEnter: api.KeyEnter, tea.KeyKpUp: api.KeyUp, tea.KeyKpDown: api.KeyDown, tea.KeyKpLeft: api.KeyLeft,
	tea.KeyKpRight: api.KeyRight, tea.KeyKpHome: api.KeyHome, tea.KeyKpEnd: api.KeyEnd,
	tea.KeyKpPgUp: api.KeyPageUp, tea.KeyKpPgDown: api.KeyPageDown, tea.KeyKpInsert: api.KeyInsert,
	tea.KeyKpDelete: api.KeyDelete, tea.KeyKpBegin: api.KeyKeypadBegin,

	tea.KeyCapsLock: api.KeyCapsLock, tea.KeyScrollLock: api.KeyScrollLock, tea.KeyNumLock: api.KeyNumLock,
	tea.KeyPrintScreen: api.KeyPrintScreen, tea.KeyPause: api.KeyPause, tea.KeyMenu: api.KeyMenu,

	tea.KeyMediaPlayPause: api.KeyMediaPlayPause, tea.KeyMediaStop: api.KeyMediaStop,
	tea.KeyMediaNext: api.KeyMediaNext, tea.KeyMediaPrev: api.KeyMediaPrevious,
	tea.KeyLowerVol: api.KeyVolumeDown, tea.KeyRaiseVol: api.KeyVolumeUp, tea.KeyMute: api.KeyVolumeMute,

	tea.KeyLeftShift: api.KeyLeftShift, tea.KeyRightShift: api.KeyRightShift, tea.KeyLeftCtrl: api.KeyLeftCtrl,
	tea.KeyRightCtrl: api.KeyRightCtrl, tea.KeyLeftAlt: api.KeyLeftAlt, tea.KeyRightAlt: api.KeyRightAlt,
	tea.KeyLeftSuper: api.KeyLeftSuper, tea.KeyRightSuper: api.KeyRightSuper,
}

// keypad holds the characters of keypad keys.
var keypad = map[rune]rune{
	tea.KeyKpEqual: '=', tea.KeyKpMultiply: '*', tea.KeyKpPlus: '+', tea.KeyKpComma: ',', tea.KeyKpMinus: '-',
	tea.KeyKpDecimal: '.', tea.KeyKpDivide: '/', tea.KeyKpSep: ',',
}

var modifiers = []struct {
	from tea.KeyMod
	to   api.Mods
}{
	{tea.ModShift, api.ModShift}, {tea.ModCtrl, api.ModCtrl}, {tea.ModAlt, api.ModAlt},
	{tea.ModSuper, api.ModSuper}, {tea.ModHyper, api.ModHyper}, {tea.ModMeta, api.ModMeta},
}

func wireMods(m tea.KeyMod) (out api.Mods) {
	for _, mod := range modifiers {
		if m.Contains(mod.from) {
			out |= mod.to
		}
	}
	return out
}

// wireKey describes a key for the server. ok is false for keys it does not
// know.
func wireKey(k tea.Key, release bool) (out api.Key, ok bool) {
	out = api.Key{Mods: wireMods(k.Mod), Text: k.Text, FromBytes: true}
	switch {
	case release:
		out.Action = api.KeyRelease
	case k.IsRepeat:
		out.Action = api.KeyRepeat
	}
	if code, known := keyCodes[k.Code]; known {
		out.Code, out.Text = code, ""
		return out, true
	}
	if k.Code >= tea.KeyF1 && k.Code <= tea.KeyF25 {
		out.Code = api.KeyF1 + api.KeyCode(k.Code-tea.KeyF1)
		return out, true
	}
	out.Rune = k.Code
	switch symbol, isSymbol := keypad[k.Code]; {
	case isSymbol:
		out.Rune = symbol
	case k.Code >= tea.KeyKp0 && k.Code <= tea.KeyKp9:
		out.Rune = '0' + k.Code - tea.KeyKp0
	case k.Code == tea.KeyExtended:
		out.Rune, _ = utf8.DecodeRuneInString(k.Text)
	case k.ShiftedCode != 0 && unicode.IsPrint(k.ShiftedCode):
		out.Shifted = k.ShiftedCode
	}
	return out, out.Rune > 0 && utf8.ValidRune(out.Rune) && out.Rune != utf8.RuneError
}

// repairShift undoes a fault of the key parser: with a base layout key in the
// report it takes that for the shifted character, so that holding Shift+Z on a
// German keyboard would type "y". A repeated key types what it typed before.
func repairShift(k tea.Key, before string) tea.Key {
	if k.BaseCode == 0 || k.ShiftedCode != k.BaseCode || k.Code == k.BaseCode {
		return k
	}
	k.ShiftedCode = 0
	switch {
	// Text the terminal reported itself is right; only a text the parser took
	// from the wrong character is not.
	case k.Text != string(k.BaseCode) || !k.Mod.Contains(tea.ModShift):
	case k.IsRepeat && before != "":
		k.Text = before
	default:
		k.Text = string(unicode.ToUpper(k.Code))
	}
	return k
}

// keyName is how the key table names a key: "v", "shift+h", "ctrl+b", "left".
// A symbol or digit is named by what it types, whatever keys that takes.
func keyName(k tea.Key) string {
	mods := k.Mod & (tea.ModShift | tea.ModCtrl | tea.ModAlt | tea.ModSuper | tea.ModHyper | tea.ModMeta)
	if r, n := utf8.DecodeRuneInString(k.Text); mods&^tea.ModShift == 0 && n > 0 && n == len(k.Text) &&
		r > ' ' && !unicode.IsLetter(r) {
		return k.Text
	}
	if unicode.IsUpper(k.Code) {
		k.Code = unicode.ToLower(k.Code)
		mods |= tea.ModShift
	}
	return uv.Key{Code: k.Code, BaseCode: k.BaseCode, Text: k.Text, Mod: mods}.Keystroke()
}
