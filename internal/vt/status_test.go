package vt

import (
	"slices"
	"strings"
	"testing"
)

// The reports are those of a test of herdr, see THIRD_PARTY_NOTICES.md.
func TestProgramStatus(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	const query = "\x1b]7501;?\x1b\\"
	if out := e.Write([]byte(query)); len(out.Replies) != 0 {
		t.Fatalf("reports are offered without a listener: %q", out.Replies)
	}
	var got []ProgramStatus
	e.OnProgramStatus(func(s ProgramStatus) { got = append(got, s) })
	stream := "\x1b]7501;state=working:app=claude-code\x1b\\" +
		"\x1b]7501;state=clear:id=child\x07" +
		"\x1b]7501;state=bogus\x07" +
		"\x1b]7501;state=blocked:kind=permission:app=pi\x07" +
		"\x1b]7501;state=done:app=pi\x07" +
		"\x1b]7501;state=idle:app=" + strings.Repeat("x", maxStatusApp+1) + "\x07" +
		"\x1b]7501;state=clear\x1b\\"
	for i := range len(stream) {
		e.Write([]byte{stream[i]})
	}
	want := []ProgramStatus{
		{StatusWorking, "claude-code"}, {StatusBlocked, "pi"}, {StatusIdle, "pi"}, {StatusClear, ""},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("reports = %+v, want %+v", got, want)
	}
	if out := e.Write([]byte(query)); !strings.HasPrefix(string(out.Replies), "\x1b]7501;?:states=") {
		t.Errorf("reply to the query = %q", out.Replies)
	}
}
