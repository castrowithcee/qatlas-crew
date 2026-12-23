package server

import (
	"fmt"
	"os"
	"testing"

	xwindows "github.com/charmbracelet/x/windows"
	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

func init() { systemPrograms["records"] = printRecords }

// printRecords prints the key records that its console has for a program.
func printRecords() error {
	in := windows.Handle(os.Stdin.Fd())
	if err := windows.SetConsoleMode(in, windows.ENABLE_EXTENDED_FLAGS); err != nil {
		return err
	}
	fmt.Println("ready.")
	for {
		var r xwindows.InputRecord
		var n uint32
		if err := xwindows.ReadConsoleInput(in, &r, 1, &n); err != nil {
			return err
		}
		if n == 1 && r.EventType == xwindows.KEY_EVENT {
			k := r.KeyEvent()
			fmt.Printf("%d,%d,%d,%t,%d.\n", k.VirtualKeyCode, k.VirtualScanCode, k.Char, k.KeyDown, k.ControlKeyState)
		}
	}
}

func TestAConsoleProgramGetsPressAndReleaseWithScanCode(t *testing.T) {
	tr := track(t)
	s := startServer(t, pty.Native{})
	c, _ := s.attach(80, 24)
	made := c.space(tr.launch("records"))
	c.waitScreen(made.Pane, "ready.")
	key := func(k api.Key) { c.must(api.MethodPaneKey, api.PaneKey{Pane: made.Pane, Key: k}, nil) }
	a := api.Key{Rune: 'a', Text: "a", FromBytes: true,
		Win32: &api.Win32Key{VirtualKey: 'A', ScanCode: 30, Unicode: 'a'}}
	key(a)
	c.waitScreen(made.Pane, "65,30,97,true,0.")
	a.Action = api.KeyRelease
	key(a)
	c.waitScreen(made.Pane, "65,30,97,false,0.")

	shift := api.Key{Code: api.KeyRightShift, Mods: api.ModShift, FromBytes: true,
		Win32: &api.Win32Key{VirtualKey: 0x10, ScanCode: 54, ControlState: 0x10}}
	key(shift)
	c.waitScreen(made.Pane, "16,54,0,true,16.")
	shift.Action, shift.Win32.ControlState = api.KeyRelease, 0
	key(shift)
	c.waitScreen(made.Pane, "16,54,0,false,0.")
}
