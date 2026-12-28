package doctor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// SizeText is a number of bytes for people.
func SizeText(n uint64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KiB", n>>10)
}

func processes(n int) string {
	if n == 1 {
		return "1 process"
	}
	return strconv.Itoa(n) + " processes"
}

// askLeftovers asks the running server of a session.
func askLeftovers(ctx context.Context, l store.Layout, name string) ([]api.Leftover, error) {
	s, err := session.Open(l, name)
	if err != nil {
		return nil, err
	}
	conn, err := s.Connect()
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	if err := conn.Send(&proto.Message{Kind: proto.KindRequest, ID: 1, Method: api.MethodLeftoverList}); err != nil {
		return nil, err
	}
	for {
		in, err := conn.Recv()
		if err != nil {
			return nil, err
		}
		if m := in.Message; m != nil && m.Kind == proto.KindResponse && m.ID == 1 {
			if m.Error != nil {
				return nil, errors.New("the server refused")
			}
			var res api.Leftovers
			err := json.Unmarshal(m.Result, &res)
			return res.Processes, err
		}
	}
}

const leftoversByHand = "Run 'qcrew leftover list --session NAME' for a session of 'qcrew session list'."

// checkLeftovers counts what terminals left behind in the sessions with a
// server. Command lines never become part of a finding.
func (d Deps) checkLeftovers(ctx context.Context) ([]kit.Finding, error) {
	const subject = "leftover processes"
	ctx, cancel := context.WithTimeout(ctx, leftoverTimeout)
	defer cancel()
	done := make(chan []kit.Finding, 1)
	go func() {
		sessions, err := d.Sessions(ctx)
		if err != nil {
			done <- unchecked(subject, "qcrew cannot read the sessions", leftoversByHand)
			return
		}
		var out []kit.Finding
		for _, s := range sessions {
			if s.State == ServerRunning {
				out = append(out, d.leftovers(ctx, s.Session))
			}
		}
		done <- out
	}()
	select {
	case out := <-done:
		return out, nil
	case <-ctx.Done():
		return unchecked(subject, "the sessions did not answer in time", leftoversByHand), nil
	}
}

// LeftoversID is the ID of the finding about the leftover processes of a session.
func LeftoversID(session string) string { return "leftovers." + sessionID(session) }

func (d Deps) leftovers(ctx context.Context, name string) kit.Finding {
	f := kit.Finding{ID: LeftoversID(name), Subject: "leftover processes of session " + clean(name),
		Severity: kit.SeverityOK}
	found, err := d.Leftovers(ctx, name)
	if err != nil {
		f.Severity, f.Reason = kit.SeverityUnchecked, "its server cannot list them, it may be older than this qcrew"
		f.NextStep = "Run 'qcrew session restart " + clean(name) + "', which keeps the programs. Then run doctor again."
		return f
	}
	var count int
	var memory uint64
	var cpu int64
	for _, p := range found {
		if p.Service == "" { // known services are meant to stay
			count, memory, cpu = count+1, memory+p.Memory, cpu+p.CPUMS
		}
	}
	if count == 0 {
		return f
	}
	f.Severity = kit.SeverityWarning
	f.Cause = fmt.Sprintf("%s left behind by terminals, using %s of memory and %s of processor time",
		processes(count), SizeText(memory), (time.Duration(cpu) * time.Millisecond).Round(time.Second))
	f.NextStep = "Run 'qcrew leftover list --session " + clean(name) + "' to see them."
	return f
}
