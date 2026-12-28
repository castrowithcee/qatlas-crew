package testutil

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestMain lets the test binary be a process that runs until its input ends.
func TestMain(m *testing.M) {
	if os.Getenv("TESTUTIL_WAITS") != "" {
		_, _ = os.Stdout.WriteString("runs\n")
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	os.Exit(m.Run())
}

func TestAliveSinceTellsAProcessFromALaterOne(t *testing.T) {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "TESTUTIL_WAITS=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid, seen := cmd.Process.Pid, time.Now()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	if _, err := bufio.NewReader(out).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if !AliveSince(pid, seen) {
		t.Error("the process that runs counts as ended")
	}
	if AliveSince(pid, seen.Add(-time.Minute)) {
		t.Error("the process counts as one that had its id before it began")
	}
	_ = in.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if AliveSince(pid, seen) {
		t.Error("the process that has ended counts as running")
	}
}
