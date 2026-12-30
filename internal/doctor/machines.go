package doctor

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
)

// checkMachines looks at all enabled machines at once and returns when every ssh has ended.
func (d Deps) checkMachines(ctx context.Context) ([]kit.Finding, error) {
	all, err := d.Machines()
	if err != nil {
		return unchecked("other machines", "qcrew cannot read the list of saved machines",
			"Run 'qcrew machine list'. If it lists your machines, all is well."), nil
	}
	if !slices.ContainsFunc(all, func(m remote.Machine) bool { return m.Enabled }) {
		return nil, nil
	}
	if f := d.checkSSH(); f[0].Severity != kit.SeverityOK {
		return unchecked("other machines", "qcrew cannot reach them without ssh",
			"Fix the finding ssh under Tools, then run Doctor again."), nil
	}
	ctx, cancel := context.WithTimeout(ctx, d.MachineTimeout)
	defer cancel()
	out := make([]kit.Finding, 0, len(all))
	for _, m := range all {
		if m.Enabled {
			out = append(out, kit.Finding{ID: "machines.m" + m.ID[:min(8, len(m.ID))], Subject: "machine " + clean(m.Name)})
		}
	}
	var wait sync.WaitGroup
	i := 0
	for _, m := range all {
		if !m.Enabled {
			continue
		}
		f := &out[i]
		i++
		wait.Add(1)
		go func() {
			defer wait.Done()
			s := d.SSH(m)
			if end, ok := ctx.Deadline(); ok && s.Timeout == 0 {
				s.Timeout = time.Until(end)
			}
			in, err := s.Detect(ctx)
			d.machine(f, m, in, err)
		}()
	}
	wait.Wait()
	return out, nil
}

// machine fills f. Nothing that the other machine wrote gets into it but its checked version.
func (d Deps) machine(f *kit.Finding, m remote.Machine, in remote.Install, err error) {
	name := remote.Word(clean(m.Name))
	reconnect := "Run 'qcrew machine reconnect " + name + "' in a terminal."
	set := func(severity kit.Severity, cause, next string) {
		f.Severity, f.Cause, f.NextStep = severity, cause, next
	}
	manual := "Check it yourself with '" + clean(remote.Command(d.SSHProgram, m.SSHConfig, m.Target)) + "'."
	switch {
	case errors.Is(err, remote.ErrAuthRequired):
		set(kit.SeverityWarning, "ssh needs you to log in", reconnect)
	case errors.Is(err, remote.ErrHostKeyUnknown):
		set(kit.SeverityWarning, "its host key is not known yet", manual+" Accept it only if the fingerprint is right.")
	case errors.Is(err, remote.ErrHostKeyChanged):
		set(kit.SeverityError, "its host key has changed, which can be an attack", manual)
	case errors.Is(err, remote.ErrUnreachable) || errors.Is(err, context.DeadlineExceeded):
		set(kit.SeverityError, "it cannot be reached", manual)
	case err != nil:
		f.Severity, f.Reason = kit.SeverityUnchecked, "qcrew cannot tell which qcrew it has"
		f.NextStep = "Run 'qcrew machine status " + name + "'. Version " + d.Version + " there means all is well."
	case in.State == remote.Missing:
		set(kit.SeverityWarning, "qcrew is not installed there", reconnect)
	case in.Version == "":
		f.Severity, f.Reason = kit.SeverityUnchecked, "qcrew there does not tell its version"
		f.NextStep = "Run 'qcrew --version' there. " + d.Version + " means all is well."
	case session.Older(in.Version, d.Version):
		set(kit.SeverityWarning, "qcrew there is "+in.Version+", here it is "+d.Version, reconnect)
	case session.Older(d.Version, in.Version):
		set(kit.SeverityWarning, "qcrew there is "+in.Version+", newer than here ("+d.Version+")",
			"Update this machine with 'qcrew update'.")
	case in.Version != d.Version:
		set(kit.SeverityInfo, "qcrew there is "+in.Version+", here it is "+d.Version, reconnect)
	default:
		f.Severity = kit.SeverityOK
	}
}
