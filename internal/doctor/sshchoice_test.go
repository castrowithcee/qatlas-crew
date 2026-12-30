package doctor

import (
	"path/filepath"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
)

func TestChosenSSH(t *testing.T) {
	d, _ := machineDeps(t, "ok.example")
	chosen := filepath.Join(t.TempDir(), "open ssh", program("ssh"))
	d.SSHProgram = chosen
	if f := one(t, d, "ssh", kit.SeverityError); !strings.Contains(f.Cause, "ssh_program") {
		t.Errorf("ssh: %+v", f)
	}
	one(t, d, "machines", kit.SeverityUnchecked)

	write(t, chosen, "", 0o700)
	d.Environ = []string{"PATH=" + t.TempDir()} // the chosen one needs none in PATH
	one(t, d, "ssh", kit.SeverityOK)
	one(t, d, "machines", kit.SeverityOK)
}
