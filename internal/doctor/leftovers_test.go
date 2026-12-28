package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestLeftoverFinding(t *testing.T) {
	d := testDeps(t)
	d.Sessions = func(context.Context) ([]Server, error) {
		return []Server{{Session: "work", State: ServerRunning}, {Session: "gone", State: ServerInterrupted}}, nil
	}
	found := []api.Leftover{
		{PID: 1, Args: []string{"tool", "--token=secret"}, Name: "tool", Memory: 3 << 20, CPUMS: 2000},
		{PID: 2, Service: "tmux", Memory: 1 << 30},
	}
	var failure error
	d.Leftovers = func(context.Context, string) ([]api.Leftover, error) { return found, failure }

	f := one(t, d, "leftovers", kit.SeverityWarning)
	want := "1 process left behind by terminals, using 3.0 MiB of memory and 2s of processor time"
	if f.Cause != want || !strings.Contains(f.NextStep, "leftover list --session work'") {
		t.Errorf("unexpected %+v", f)
	}
	if text := f.Subject + f.Cause + f.NextStep; strings.Contains(text, "secret") || strings.Contains(text, "tool") {
		t.Errorf("a command line is in %q", text)
	}
	found = found[1:]
	one(t, d, "leftovers", kit.SeverityOK)
	failure = errors.New("unknown method")
	one(t, d, "leftovers", kit.SeverityUnchecked)
}
