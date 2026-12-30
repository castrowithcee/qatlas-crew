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
