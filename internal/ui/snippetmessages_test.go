package ui

import "testing"

func (f *fixture) wantMessage(part, text string) {
	f.t.Helper()
	if got := f.form().messagesAt(part); len(got) == 0 || got[0].text != text {
		f.t.Errorf("at %q: %v, want %q", part, got, text)
	}
}

func (f *fixture) wantNoMessage(part string) {
	f.t.Helper()
	if got := f.form().messagesAt(part); len(got) != 0 {
		f.t.Errorf("at %q: %v, want nothing", part, got)
	}
}

func TestSnippetMessagesStandAtTheirFields(t *testing.T) {
	f, _ := newSnippet(t, wide, 40)
	f.press("ctrl+s")
	f.wantMessage(partName, "Give the snippet a name.")
	f.wantMessage(partText, "Type the command.")
	f.says("Give the snippet a name.")
	f.says("Type the command.")
	if f.form().focus != partName {
		t.Errorf("the keyboard is at %q", f.form().focus)
	}
	f.put("n")
	f.wantNoMessage(partName)
	f.wantMessage(partText, "Type the command.")
	f.press("ctrl+s")
	if f.form().focus != partText {
		t.Errorf("the keyboard is at %q", f.form().focus)
	}
	f.put("echo '{{x}}'")
	f.wantNoMessage(partText)
	f.press("ctrl+s")
	f.says("must not stand in quotes")
}

func TestSnippetScriptMessagesStandAtTheirFields(t *testing.T) {
	f, _ := newSnippet(t, wide, 40)
	f.put("backup")
	f.pressPart("kind:script")
	f.press("ctrl+s")
	f.wantMessage(partFile, "Name the file in your scripts folder, such as backup/db.sh.")
	f.wantMessage(partText, "Write the script.")
	f.wantNoMessage(partName)
	if f.form().focus != partFile {
		t.Errorf("the keyboard is at %q", f.form().focus)
	}
}

func TestSnippetSaveJumpsToTheMessageOnALowScreen(t *testing.T) {
	f, _ := newSnippet(t, wide, 14)
	f.put("n")
	f.formTo("os:windows")
	f.press("ctrl+s")
	if f.form().focus != partText {
		t.Fatalf("the keyboard is at %q", f.form().focus)
	}
	f.says("Type the command.")
}
