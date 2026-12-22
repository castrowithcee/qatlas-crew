package vt

import "go.mitchellh.com/libghostty"

// KeyCode names a key.
type KeyCode int

// Key codes. KeyRune, the zero value, is a character key. KeyF1 to KeyF25 are
// consecutive.
const (
	KeyRune KeyCode = iota
	KeyEnter
	KeyTab
	KeyBackTab
	KeyBackspace
	KeyEscape
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyDelete
	KeyCapsLock
	KeyScrollLock
	KeyNumLock
	KeyPrintScreen
	KeyPause
	KeyMenu
	KeyKeypadBegin
	KeyMediaPlayPause
	KeyMediaStop
	KeyMediaNext
	KeyMediaPrevious
	KeyVolumeDown
	KeyVolumeUp
	KeyVolumeMute
	KeyLeftShift
	KeyRightShift
	KeyLeftCtrl
	KeyRightCtrl
	KeyLeftAlt
	KeyRightAlt
	KeyLeftSuper
	KeyRightSuper
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	KeyF13
	KeyF14
	KeyF15
	KeyF16
	KeyF17
	KeyF18
	KeyF19
	KeyF20
	KeyF21
	KeyF22
	KeyF23
	KeyF24
	KeyF25
)

var ghosttyKeys = map[KeyCode]libghostty.Key{
	KeyEnter:          libghostty.KeyEnter,
	KeyTab:            libghostty.KeyTab,
	KeyBackspace:      libghostty.KeyBackspace,
	KeyEscape:         libghostty.KeyEscape,
	KeyUp:             libghostty.KeyArrowUp,
	KeyDown:           libghostty.KeyArrowDown,
	KeyLeft:           libghostty.KeyArrowLeft,
	KeyRight:          libghostty.KeyArrowRight,
	KeyHome:           libghostty.KeyHome,
	KeyEnd:            libghostty.KeyEnd,
	KeyPageUp:         libghostty.KeyPageUp,
	KeyPageDown:       libghostty.KeyPageDown,
	KeyInsert:         libghostty.KeyInsert,
	KeyDelete:         libghostty.KeyDelete,
	KeyCapsLock:       libghostty.KeyCapsLock,
	KeyScrollLock:     libghostty.KeyScrollLock,
	KeyNumLock:        libghostty.KeyNumLock,
	KeyPrintScreen:    libghostty.KeyPrintScreen,
	KeyPause:          libghostty.KeyPause,
	KeyMenu:           libghostty.KeyContextMenu,
	KeyKeypadBegin:    libghostty.KeyNumpadBegin,
	KeyMediaPlayPause: libghostty.KeyMediaPlayPause,
	KeyMediaStop:      libghostty.KeyMediaStop,
	KeyMediaNext:      libghostty.KeyMediaTrackNext,
	KeyMediaPrevious:  libghostty.KeyMediaTrackPrevious,
	KeyVolumeDown:     libghostty.KeyAudioVolumeDown,
	KeyVolumeUp:       libghostty.KeyAudioVolumeUp,
	KeyVolumeMute:     libghostty.KeyAudioVolumeMute,
	KeyLeftShift:      libghostty.KeyShiftLeft,
	KeyRightShift:     libghostty.KeyShiftRight,
	KeyLeftCtrl:       libghostty.KeyControlLeft,
	KeyRightCtrl:      libghostty.KeyControlRight,
	KeyLeftAlt:        libghostty.KeyAltLeft,
	KeyRightAlt:       libghostty.KeyAltRight,
	KeyLeftSuper:      libghostty.KeyMetaLeft,
	KeyRightSuper:     libghostty.KeyMetaRight,
	KeyF1:             libghostty.KeyF1,
	KeyF2:             libghostty.KeyF2,
	KeyF3:             libghostty.KeyF3,
	KeyF4:             libghostty.KeyF4,
	KeyF5:             libghostty.KeyF5,
	KeyF6:             libghostty.KeyF6,
	KeyF7:             libghostty.KeyF7,
	KeyF8:             libghostty.KeyF8,
	KeyF9:             libghostty.KeyF9,
	KeyF10:            libghostty.KeyF10,
	KeyF11:            libghostty.KeyF11,
	KeyF12:            libghostty.KeyF12,
	KeyF13:            libghostty.KeyF13,
	KeyF14:            libghostty.KeyF14,
	KeyF15:            libghostty.KeyF15,
	KeyF16:            libghostty.KeyF16,
	KeyF17:            libghostty.KeyF17,
	KeyF18:            libghostty.KeyF18,
	KeyF19:            libghostty.KeyF19,
	KeyF20:            libghostty.KeyF20,
	KeyF21:            libghostty.KeyF21,
	KeyF22:            libghostty.KeyF22,
	KeyF23:            libghostty.KeyF23,
	KeyF24:            libghostty.KeyF24,
	KeyF25:            libghostty.KeyF25,
}

var ghosttyRuneKeys = runeKeys()

func runeKeys() map[rune]libghostty.Key {
	keys := map[rune]libghostty.Key{
		'`':  libghostty.KeyBackquote,
		'\\': libghostty.KeyBackslash,
		'[':  libghostty.KeyBracketLeft,
		']':  libghostty.KeyBracketRight,
		',':  libghostty.KeyComma,
		'=':  libghostty.KeyEqual,
		'-':  libghostty.KeyMinus,
		'.':  libghostty.KeyPeriod,
		'\'': libghostty.KeyQuote,
		';':  libghostty.KeySemicolon,
		'/':  libghostty.KeySlash,
		' ':  libghostty.KeySpace,
	}
	for i, k := range []libghostty.Key{
		libghostty.KeyA, libghostty.KeyB, libghostty.KeyC, libghostty.KeyD, libghostty.KeyE,
		libghostty.KeyF, libghostty.KeyG, libghostty.KeyH, libghostty.KeyI, libghostty.KeyJ,
		libghostty.KeyK, libghostty.KeyL, libghostty.KeyM, libghostty.KeyN, libghostty.KeyO,
		libghostty.KeyP, libghostty.KeyQ, libghostty.KeyR, libghostty.KeyS, libghostty.KeyT,
		libghostty.KeyU, libghostty.KeyV, libghostty.KeyW, libghostty.KeyX, libghostty.KeyY,
		libghostty.KeyZ,
	} {
		keys['a'+rune(i)] = k
	}
	for i, k := range []libghostty.Key{
		libghostty.KeyDigit0, libghostty.KeyDigit1, libghostty.KeyDigit2, libghostty.KeyDigit3,
		libghostty.KeyDigit4, libghostty.KeyDigit5, libghostty.KeyDigit6, libghostty.KeyDigit7,
		libghostty.KeyDigit8, libghostty.KeyDigit9,
	} {
		keys['0'+rune(i)] = k
	}
	return keys
}

// ghosttyMods drops Hyper and Meta, which libghostty does not know.
func ghosttyMods(m Mods) libghostty.Mods {
	var out libghostty.Mods
	for mod, g := range map[Mods]libghostty.Mods{
		ModShift: libghostty.ModShift, ModCtrl: libghostty.ModCtrl,
		ModAlt: libghostty.ModAlt, ModSuper: libghostty.ModSuper,
	} {
		if m&mod != 0 {
			out |= g
		}
	}
	return out
}
