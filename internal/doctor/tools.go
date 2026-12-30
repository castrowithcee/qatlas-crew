package doctor

import (
	"context"
	"errors"
	"io/fs"
	"os"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

func (d Deps) checkTool(name, version, next string) func() []kit.Finding {
	return func() []kit.Finding {
		found, searched := inPath(d.GOOS, d.Environ, name)
		switch {
		case !searched:
			return unchecked(name, "qcrew cannot search for it, PATH is empty",
				"Run '"+version+"' in a terminal. A version number means all is well.")
		case len(found) == 0:
			return problem(kit.SeverityError, name, name+" is not in PATH", next)
		}
		return ok(name)
	}
}

// checkSSH looks at the ssh that reaches other machines: the chosen one, else the one in PATH.
func (d Deps) checkSSH() []kit.Finding {
	if d.SSHProgram == "" {
		return d.checkTool("ssh", "ssh -V", "Install the OpenSSH client and make sure it is in PATH.")()
	}
	if remote.CheckProgram(d.SSHProgram) != nil {
		return problem(kit.SeverityError, "ssh", "the setting ssh_program names "+clean(d.SSHProgram)+", which cannot be started",
			"Choose another ssh in the settings under Terminal.")
	}
	return ok("ssh")
}

// exists says whether the folder of an agent is there, also one that cannot be looked at. Without it the agent
// is not in use here, whatever a look at it reports.
func exists(folder string) bool {
	_, err := os.Stat(folder)
	return folder != "" && !errors.Is(err, fs.ErrNotExist)
}

func (d Deps) checkIntegrations() []kit.Finding {
	env := integration.FromEnviron(d.GOOS, d.Environ)
	if env.Home == "" {
		return unchecked("integrations", "qcrew cannot tell, it does not know your home folder",
			"Run 'qcrew integration list' where HOME is set. \"installed\" means all is well.")
	}
	var out []kit.Finding
	for _, s := range integration.Statuses(env) {
		f := kit.Finding{ID: "integrations." + s.ID, Subject: "integration for " + s.Name, Severity: kit.SeverityOK}
		switch {
		case s.State != integration.Installed && s.State != integration.Outdated && (s.Problem == "" || !exists(s.Dir)):
			continue // not in use
		case s.Problem != "":
			// The problem can quote the settings file of the agent, so it stays out.
			f.Severity, f.Reason = kit.SeverityUnchecked, "qcrew cannot read its files"
			f.NextStep = "Run 'qcrew integration list' to see why. \"installed\" means all is well."
		case s.State == integration.Outdated:
			install := "qcrew integration install " + s.ID
			f.Severity, f.Cause = kit.SeverityWarning, "the installed integration is out of date"
			f.NextStep = "Run '" + install + "'."
			id := s.ID
			f.Repair = &kit.Repair{
				Summary: "Update the integration for " + s.Name, Display: []string{install},
				Run: func(context.Context) error {
					if _, err := integration.Install(env, id); err != nil {
						return errors.New("the integration was not updated, run '" + install + "' to see why")
					}
					return nil
				},
			}
		}
		out = append(out, f)
	}
	return out
}
