package browser

import (
	"os"

	"golang.org/x/sys/windows"
)

// Open shows a web address in the user's browser.
func Open(raw string) error {
	if !Valid(raw) || !reachable("windows", os.Getenv) {
		return ErrNoBrowser
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	address, err := windows.UTF16PtrFromString(raw)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, address, nil, nil, windows.SW_SHOWNORMAL)
}
