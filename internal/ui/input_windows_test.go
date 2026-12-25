package ui

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// envConsoleChild marks the test process that reads its console.
const envConsoleChild = "QCREW_TEST_CONSOLE_CHILD"

// recordReader notes the keys it gets and ends with the release of Escape.
type recordReader struct{ got []string }

func (r *recordReader) Init() tea.Cmd  { return nil }
func (r *recordReader) View() tea.View { return tea.NewView("") }

func (r *recordReader) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case consoleKey:
		r.got = append(r.got, fmt.Sprintf("%d,%d,%d,%t,%d", msg.key, msg.scan, msg.char, msg.down, msg.state))
		if msg.key == vkEscape && !msg.down {
			return r, tea.Quit
		}
	case tea.PasteMsg:
		r.got = append(r.got, fmt.Sprintf("paste=%s", msg.Content))
	}
	return r, nil
}

func readConsole(t *testing.T) {
	options, closeInput, err := openInput(nil)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("ready.")
	r := &recordReader{}
	_, err = tea.NewProgram(r, options...).Run()
	closeInput()
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range r.got {
		fmt.Printf("got:%s.\n", got)
	}
}

// The test binary runs in a terminal and reads its console like the client.
func TestTheConsoleReportsPressAndReleaseWithScanCode(t *testing.T) {
	if os.Getenv(envConsoleChild) != "" {
		readConsole(t)
		return
	}
	t.Setenv("QCREW_CONPTY_DIR", "none")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	term, err := pty.Start(pty.Options{
		Command: []string{exe, "-test.run=^TestTheConsoleReportsPressAndReleaseWithScanCode$", "-test.timeout=1m"},
		Dir:     t.TempDir(), Env: []string{envConsoleChild + "=1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Kill() })
	var mu sync.Mutex
	var out strings.Builder
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := term.Read(buf)
			mu.Lock()
			out.Write(buf[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	has := func(want string) bool {
		mu.Lock()
		defer mu.Unlock()
		return strings.Contains(out.String(), want)
	}
	testutil.WaitFor(t, deadline, "the console", func() bool { return has("ready.") })
	// What a terminal writes for Shift+7 on a German keyboard, a paste and Escape.
	for _, input := range []string{
		"\x1b[16;42;0;1;16;1_\x1b[55;8;47;1;16;1_\x1b[55;8;47;0;16;1_\x1b[16;42;0;0;0;1_",
		"\x1b[200~pasted\x1b[201~", "\x1b[27;1;27;1;0;1_\x1b[27;1;27;0;0;1_",
	} {
		if _, err := term.Write([]byte(input)); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{"16,42,0,true,16", "55,8,47,true,16", "55,8,47,false,16", "16,42,0,false,0",
		"paste=pasted", "27,1,27,true,0", "27,1,27,false,0"} {
		if !testutil.Wait(deadline, func() bool { return has("got:" + want + ".") }) {
			mu.Lock()
			defer mu.Unlock()
			t.Fatalf("no %s in %q", want, out.String())
		}
	}
	if res, err := term.Wait(); err != nil || res.ExitCode != 0 {
		t.Errorf("the reader ended with %+v, %v", res, err)
	}
}
