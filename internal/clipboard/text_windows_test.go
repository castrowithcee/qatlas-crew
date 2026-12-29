package clipboard

import "testing"

// It puts back the text that was on the clipboard before.
func TestWrittenTextIsWhatOthersPaste(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("SSH_TTY", "")
	if before := readWindowsText(); before != "" {
		t.Cleanup(func() { Write(before) })
	}
	for _, text := range []string{"sudo true", "ü😀 done", "one\r\ntwo\n"} {
		Write(text)
		if got := readWindowsText(); got != text {
			t.Errorf("the clipboard has %+q, want %+q", got, text)
		}
	}
}
