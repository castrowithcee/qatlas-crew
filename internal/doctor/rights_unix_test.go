//go:build unix

package doctor

import (
	"context"
	"os"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
)

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestRightsRepair(t *testing.T) {
	d := testDeps(t)
	one(t, d, "rights", kit.SeverityOK) // nothing there yet
	if err := d.Layout.Ensure(); err != nil {
		t.Fatal(err)
	}
	write(t, d.Layout.ConfigFile(), "format: 1\n", 0o644)
	one(t, d, "rights", kit.SeverityOK)
	if err := os.Chmod(d.Layout.Logs(), 0o755); err != nil {
		t.Fatal(err)
	}
	one(t, d, "rights", kit.SeverityWarning)
	if err := os.Chmod(d.Layout.ConfigFile(), 0o066); err != nil {
		t.Fatal(err)
	}
	f := one(t, d, "rights", kit.SeverityError)
	if mode(t, d.Layout.Logs()) != 0o755 {
		t.Fatal("checking changed the rights")
	}
	if err := f.Repair.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	one(t, d, "rights", kit.SeverityOK)
	if got := mode(t, d.Layout.ConfigFile()); got != 0o644 {
		t.Errorf("config.yaml has %o", got)
	}
}

func TestRightsDoNotFollowLinks(t *testing.T) {
	d := testDeps(t)
	if err := d.Layout.Ensure(); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Chmod(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(d.Layout.Logs(), 0o755); err != nil {
		t.Fatal(err)
	}
	f := one(t, d, "rights", kit.SeverityWarning)
	// The folder becomes a link between check and repair.
	if err := os.Remove(d.Layout.Logs()); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, d.Layout.Logs()); err != nil {
		t.Fatal(err)
	}
	if err := f.Repair.Run(context.Background()); err == nil {
		t.Error("want the failure of the repair")
	}
	one(t, d, "rights", kit.SeverityUnchecked)
	if mode(t, outside) != 0o755 {
		t.Error("the target of the link was changed")
	}
}
