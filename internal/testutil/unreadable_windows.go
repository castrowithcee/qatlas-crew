package testutil

import (
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

// DenyRead takes the right to read the file name away until the test ends.
func DenyRead(t testing.TB, name string) {
	t.Helper()
	set := func(sddl string) error {
		sd, err := windows.SecurityDescriptorFromString(sddl)
		if err != nil {
			return err
		}
		list, _, err := sd.DACL()
		if err != nil {
			return err
		}
		return windows.SetNamedSecurityInfo(name, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, list, nil)
	}
	if err := dropBackupRight(); err != nil {
		t.Fatal(err)
	}
	// Only reading the data is denied, so the file can still be listed, restored and removed.
	if err := set("D:P(D;;0x1;;;WD)(A;;FA;;;WD)"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = set("D:P(A;;FA;;;WD)") })
	if f, err := os.Open(name); err == nil {
		_ = f.Close()
		t.Fatal("the file can still be read")
	}
}

// dropBackupRight gives up the privilege to read files whatever their rights say. Processes started from an MSYS shell
// as an administrator have it switched on, and package os opens files so that it counts.
func dropBackupRight() error {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES, &token); err != nil {
		return err
	}
	defer func() { _ = token.Close() }()
	name, err := windows.UTF16PtrFromString("SeBackupPrivilege")
	if err != nil {
		return err
	}
	off := windows.Tokenprivileges{PrivilegeCount: 1} // no attributes: disabled
	if err := windows.LookupPrivilegeValue(nil, name, &off.Privileges[0].Luid); err != nil {
		return err
	}
	return windows.AdjustTokenPrivileges(token, false, &off, 0, nil, nil)
}
