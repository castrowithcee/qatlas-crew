package remote

import (
	"context"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/testutil/sshserver"
)

// A measurement, not a test: how long the key exchange takes while the machine compiles, as in the final check. It
// fails on purpose on Windows to show the times.
func TestAKeyExchangeUnderLoad(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only of interest on Windows")
	}
	server := sshserver.Start(t, sshserver.Options{})
	config := server.HostBlock(t, sshserver.Target, "KexAlgorithms "+classicKex)
	once := func(what string) {
		for _, program := range installed(t) {
			s := kexSSH(t, config)
			quiet, err := s.quietConfig("LogLevel ERROR")
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			began := time.Now()
			said := s.probe(ctx, program, quiet, true)
			took := time.Since(began)
			cancel()
			_, err = parseKeyExchange(said)
			t.Logf("%s: %s took %s, %d bytes, %v", what, program, took.Round(time.Millisecond), len(said), err)
		}
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan struct{})
	for range 3 {
		cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-run", "^$", "../...")
		cmd.Env = append(cmd.Environ(), "GOCACHE="+t.TempDir())
		cmd.WaitDelay = time.Second
		go func() {
			out, err := cmd.CombinedOutput()
			t.Logf("load ended: %v, %d bytes", err, len(out))
			done <- struct{}{}
		}()
	}
	time.Sleep(20 * time.Second)
	for range 40 {
		once("busy")
		time.Sleep(2 * time.Second)
	}
	stop()
	for range 3 {
		<-done
	}
	once("idle")
	t.Error("the times are above")
}
