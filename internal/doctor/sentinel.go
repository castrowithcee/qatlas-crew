package doctor

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/sentinel"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const sentinelOff = "qcrew sentinel off"

// checkSentinel reports nothing while Sentinel is off and left no hook behind.
func (d Deps) checkSentinel(ctx context.Context) []kit.Finding {
	on, err := sentinel.Enabled(d.Layout)
	if err != nil {
		return d.sentinelSwitch(err)
	}
	env := integration.FromEnviron(d.GOOS, d.Environ)
	if env.Home == "" {
		if !on {
			return nil
		}
		return unchecked("Sentinel", "qcrew cannot tell, it does not know your home folder",
			"Run 'qcrew sentinel status' where HOME is set. \"protected\" means all is well.")
	}
	var out []kit.Finding
	if on {
		out = d.nodeFindings(sentinel.FindNode(ctx, d.Layout), env.Home)
	}
	for _, g := range integration.GuardStatuses(env, sentinel.Guard) {
		if f, ok := d.guardFinding(env, g, on); ok {
			out = append(out, f)
		}
	}
	return out
}

func (d Deps) sentinelSwitch(err error) []kit.Finding {
	cause := "its switch cannot be read, so every tool call in Crew is denied"
	next := "Run '" + sentinelOff + "' to remove the hooks, then repair or remove the file in " +
		clean(d.Layout.Sentinel()) + "."
	var format *store.FormatError
	if errors.As(err, &format) {
		next = "Update qcrew, a newer version wrote the file in " + clean(d.Layout.Sentinel()) + ". '" +
			sentinelOff + "' removes the hooks."
	}
	return problem(kit.SeverityError, "Sentinel", cause, next)
}

func (d Deps) nodeFindings(n sentinel.Node, home string) []kit.Finding {
	var cause string
	switch {
	case n.Err == nil:
		return nil
	case errors.Is(n.Err, sentinel.ErrNodeTooOld):
		cause = sentinel.ErrNodeTooOld.Error()
	case errors.Is(n.Err, sentinel.ErrNodeMissing):
		cause = sentinel.ErrNodeMissing.Error()
	default:
		cause = sentinel.ErrNodeBroken.Error()
	}
	f := problem(kit.SeverityError, "Node.js for Sentinel", cause+", so every tool call in Crew is denied",
		"Install Node.js 22 or newer and make sure it is in PATH, or run '"+sentinelOff+"'.")
	f[0].ID = "sentinel.node"
	d.offerDownload(&f[0], home)
	return f
}

// offerDownload adds the download as a repair. Its summary says all a yes is given to, as some questions show only
// that. A --confirm that names no finding gets no repair, for it was given without knowing of a download.
func (d Deps) offerDownload(f *kit.Finding, home string) {
	o, ok := sentinel.NodeOffer(d.Layout)
	if !ok {
		return
	}
	host := o.URL
	if u, err := url.Parse(o.URL); err == nil {
		host = u.Host
	}
	what := fmt.Sprintf("Node.js %s, %d MB from %s into %s", o.Version, api.Megabytes(o.Size), host,
		clean(sentinel.ShortDir(o.Dir, home)))
	f.NextStep = "Run 'qcrew sentinel download' to get " + what +
		". Or install Node.js 22 or newer into PATH, or run '" + sentinelOff + "'."
	if d.NamedOnly != nil && d.NamedOnly() {
		f.NextStep += " --confirm downloads only when named: 'qcrew doctor --confirm sentinel.node'."
		return
	}
	f.Repair = &kit.Repair{
		Summary: "Download " + what,
		Display: []string{"qcrew sentinel download", "Source: " + o.URL, "Nothing else on the system changes."},
		Run: func(ctx context.Context) error {
			_, err := sentinel.DownloadNode(ctx, d.Layout, nil)
			return err
		},
	}
}

// doubtFinding says why an agent may not run its installed hook.
func doubtFinding(f kit.Finding, g integration.GuardStatus) kit.Finding {
	f.Cause, f.NextStep = g.Doubt, "Run 'qcrew sentinel status' to see it again after that."
	if g.Unsure {
		f.Severity, f.Cause, f.Reason = kit.SeverityUnchecked, "", g.Doubt
	}
	return f
}

func absent(g integration.GuardStatus) bool { return !g.Found && !g.HasDir }

// guardFinding is what is wrong with the hook of an agent, if anything.
func (d Deps) guardFinding(env integration.Env, g integration.GuardStatus, on bool) (kit.Finding, bool) {
	f := kit.Finding{ID: "sentinel." + g.ID, Subject: "Sentinel hook of " + g.Name, Severity: kit.SeverityWarning}
	command, remove := "qcrew sentinel on", false
	switch {
	case g.Problem != "":
		if !on || !exists(g.Dir) {
			return f, false
		}
		// The problem can quote the settings file of the agent, so it stays out.
		f.Severity, f.Reason = kit.SeverityUnchecked, "qcrew cannot read its settings"
		f.NextStep = "Run 'qcrew sentinel status' to see why. \"protected\" means all is well."
		return f, true
	case on && g.State == integration.GuardPresent && g.Doubt != "":
		return doubtFinding(f, g), true
	case !on && g.State != integration.GuardMissing:
		f.Cause, command, remove = "Sentinel is off, but its hook is left", sentinelOff, true
	case !on || absent(g) || g.State == integration.GuardPresent:
		return f, false
	case !g.HasDir:
		f.Cause = "it has not made its settings folder yet, so it has no hook"
		f.NextStep = "Start it once, then run '" + command + "'."
		return f, true
	case g.State == integration.GuardOutdated:
		f.Cause = "the hook is out of date"
	default:
		f.Severity, f.Cause = kit.SeverityError, "the hook is missing, so its calls are not checked"
	}
	f.NextStep = "Run '" + command + "'."
	f.Repair = &kit.Repair{
		Summary: "Repair the Sentinel hook of " + g.Name, Display: []string{command},
		Run: func(context.Context) error {
			if _, err := integration.SetGuards(env, sentinel.Guard, remove); err != nil {
				return errors.New("the hook was not changed, run '" + command + "' to see why")
			}
			return nil
		},
	}
	return f, true
}
