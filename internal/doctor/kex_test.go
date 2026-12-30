package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/session"
)

// fakeKex logs what ssh -o LogLevel=DEBUG2 does, as the target says.
func fakeKex(dir, target string) int {
	const pq, old = "mlkem768x25519-sha256", "curve25519-sha256"
	kind, _, _ := strings.Cut(target, ".")
	offered := map[string][3]string{
		"classichere":  {old, pq + "," + old, old},
		"classicthere": {pq + "," + old, old, old},
		"classicboth":  {old, old, old},
		"apart":        {pq + "," + old, "sntrup761x25519-sha512," + old, old},
		"strange":      {pq, pq, "new-\x1b[31mmethod"},
	}
	switch kind {
	case "hang":
		if _, ok, err := session.TryLock(filepath.Join(dir, "kex."+target)); !ok || err != nil {
			return 255
		}
		time.Sleep(time.Minute)
		return 255
	case "down":
		fmt.Fprintln(os.Stderr, "ssh: connect to host example.com port 22: Connection refused")
		return 255
	}
	k, ok := offered[kind]
	if !ok {
		k = [3]string{pq + "," + old, pq + "," + old, pq}
	}
	fmt.Fprintf(os.Stderr, "debug2: local client KEXINIT proposal\r\ndebug2: KEX algorithms: %s\r\n"+
		"debug2: peer server KEXINIT proposal\r\ndebug2: KEX algorithms: %s\r\ndebug1: kex: algorithm: %s\r\n"+
		"Host key verification failed.\r\n", k[0], k[1], k[2])
	return 255
}

func TestKeyExchange(t *testing.T) {
	for target, want := range map[string]struct {
		severity   kit.Severity
		said, next string
	}{
		"ok.example":           {kit.SeverityOK, "mlkem768x25519-sha256, post-quantum", ""},
		"classichere.example":  {kit.SeverityInfo, "the ssh here offers no", "settings under Terminal"},
		"classicthere.example": {kit.SeverityInfo, "the SSH server there offers no", "Update OpenSSH there."},
		"classicboth.example":  {kit.SeverityInfo, "neither", "Update OpenSSH there."},
		"apart.example":        {kit.SeverityInfo, "not the same one", "settings under Terminal"},
		"strange.example":      {kit.SeverityUnchecked, "does not know the method", ""},
		"down.example":         {kit.SeverityUnchecked, "ended before the key exchange", ""},
	} {
		d, _ := machineDeps(t, target)
		fs := run(t, d, "machines")
		if len(fs) != 2 {
			t.Fatalf("%s: %+v", target, fs)
		}
		f := fs[1]
		if f.Severity != want.severity || !strings.Contains(f.Cause+f.Reason, want.said) ||
			!strings.Contains(f.NextStep, want.next) || strings.ContainsRune(f.Cause+f.Reason, '\x1b') {
			t.Errorf("%s: %+v", target, f)
		}
	}
}
