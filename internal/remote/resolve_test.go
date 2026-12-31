package remote

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestResolve(t *testing.T) {
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skip("no ssh")
	}
	config := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(config, []byte("Host box\n  HostName BoxHost\n  User ann\n  Port 2200\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias, err := SSH{Target: "box", Config: config}.Resolve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	full, err := SSH{Target: "ssh://ann@boxhost:2200", Config: config}.Resolve(context.Background())
	if err != nil || full != alias || alias != (Endpoint{"ann", "boxhost", "2200"}) {
		t.Error(alias, full, err)
	}
	for _, target := range []string{"", "-oProxyCommand=x", "a b", "a;b", "$(x)", "a\nb"} {
		if _, err := (SSH{Target: target, Config: config}).Resolve(context.Background()); err == nil {
			t.Errorf("%q was asked about", target)
		}
	}
}
