package integration

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

// Guard is the hook through which an agent asks qcrew before it runs a tool.
// It is an entry of its own, apart from that of the integration.
type Guard struct {
	Command string        // first argument of qcrew, the id of the agent follows
	Timeout time.Duration // the time the agent allows the hook
}

// GuardState says how the entry of an agent stands.
type GuardState string

const (
	GuardMissing  GuardState = "missing"
	GuardPresent  GuardState = "installed"
	GuardOutdated GuardState = "outdated"
)

// GuardStatus is an agent and the state of its entry.
type GuardStatus struct {
	ID, Name, Dir string
	Found         bool // the program of the agent is on the machine
	HasDir        bool // its settings folder is there
	State         GuardState
	// Problem says why the entry cannot be read or changed, "" if it can.
	Problem string
	// Doubt says why the agent may not run an installed entry, "" if nothing
	// speaks against it. Unsure means that qcrew cannot tell either way.
	Doubt  string
	Unsure bool
	// Note is what the user has to know about this agent, "" for nothing.
	Note string
}

// guardMark is in every command that was written for a Guard.
const guardMark = "qcrew-sentinel-hook"

// guardFailed is what the agent reads if qcrew cannot be run inside of Crew.
const guardFailed = "Qatlas Crew Sentinel blocked this call because qcrew did not run. Tell the user, " +
	"who can turn Sentinel off in Settings, Sentinel, or with qcrew sentinel off."

// guardDenials are the answers that refuse a call with exit 0, for agents that
// run it after every other exit code. They may not hold a single quote.
var guardDenials = map[string]string{
	"agy": `{"decision":"deny","reason":"` + guardFailed + `"}`,
}

// guardCommand lets everything through outside of Crew, without looking for
// qcrew. Inside, a qcrew that cannot run denies.
func guardCommand(goos, argument, id string) string {
	denial := guardDenials[id]
	if goos != "windows" {
		echo := func(text string) string { return `echo "` + strings.ReplaceAll(text, `"`, `\"`) + `"` }
		failed := echo(guardFailed) + " >&2; exit 2"
		if denial != "" {
			failed = echo(denial) + "; exit 0"
		}
		return `[ -n "$QCREW_PANE_ID" ] && [ -n "$QCREW_SESSION" ] || exit 0; ` +
			`bin=$QCREW_BIN_PATH; [ -x "$bin" ] || bin=qcrew; ` +
			`"$bin" ` + argument + " " + id + ` || { ` + failed + `; } # ` + guardMark
	}
	failed := []string{"[Console]::Error.WriteLine('" + guardFailed + "')", "exit 2"}
	if denial != "" {
		failed = []string{"[Console]::Out.WriteLine('" + denial + "')", "exit 0"}
	}
	// Encoded, so that Git Bash and PowerShell read the same. The streams are
	// copied as bytes, and input that qcrew does not read is no failure.
	return encodePowershell(strings.Join(append([]string{
		"# " + guardMark,
		"if (-not $env:QCREW_PANE_ID -or -not $env:QCREW_SESSION) { exit 0 }",
		"$ProgressPreference = 'SilentlyContinue'",
		"try {",
		"  $bin = $env:QCREW_BIN_PATH",
		"  if (-not $bin -or -not (Test-Path -LiteralPath $bin -PathType Leaf)) { $bin = 'qcrew' }",
		"  $start = New-Object System.Diagnostics.ProcessStartInfo",
		"  $start.FileName = $bin",
		"  $start.Arguments = '" + argument + " " + id + "'",
		"  $start.UseShellExecute = $false",
		"  $start.RedirectStandardInput = $true",
		"  $start.RedirectStandardOutput = $true",
		"  $start.RedirectStandardError = $true",
		"  $process = [System.Diagnostics.Process]::Start($start)",
		"  $out = $process.StandardOutput.BaseStream.CopyToAsync([Console]::OpenStandardOutput())",
		"  $err = $process.StandardError.BaseStream.CopyToAsync([Console]::OpenStandardError())",
		"  try { [Console]::OpenStandardInput().CopyTo($process.StandardInput.BaseStream) } catch {}",
		"  try { $process.StandardInput.Close() } catch {}",
		"  $process.WaitForExit()",
		"  $out.Wait()",
		"  $err.Wait()",
		"  if ($process.ExitCode -eq 0) { exit 0 }",
		"} catch {}",
	}, failed...), "\n"))
}

// ownGuard reports whether command was written for a Guard, on any system.
func ownGuard(command string) bool {
	if _, encoded, ok := strings.Cut(command, "-EncodedCommand "); ok {
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return false
		}
		units := make([]uint16, len(data)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(data[2*i:])
		}
		command = string(utf16.Decode(units))
	}
	return strings.Contains(command, guardMark)
}

// agent is the one with id, also one that has a hook of Sentinel only.
func agent(id string) target {
	switch id {
	case geminiCLI.id:
		return geminiCLI
	case ampCLI.id:
		return ampCLI
	}
	return targets[slices.IndexFunc(targets, func(t target) bool { return t.id == id })]
}

// present reports whether dir is the settings folder of the agent. A folder
// that other programs make too counts only with the program or its settings.
func (a guardTarget) present(e Env, t target, dir string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	if a.shared == "" || t.found(e, dir) {
		return true
	}
	_, err = os.Stat(filepath.Join(dir, a.shared))
	return err == nil
}

// GuardStatuses returns every agent that can have the entry.
func GuardStatuses(e Env, g Guard) []GuardStatus {
	var out []GuardStatus
	for _, a := range guarded {
		t := agent(a.id)
		if !t.supported(e.GOOS) {
			continue
		}
		s := GuardStatus{ID: t.id, Name: t.name, State: GuardMissing}
		dir, err := t.dir(e)
		if err != nil {
			s.Problem = err.Error()
			out = append(out, s)
			continue
		}
		s.Dir, s.Found, s.HasDir = dir, t.found(e, dir), a.present(e, t, dir)
		if s.Found || s.HasDir {
			s.Note = a.note
			if a.lacks != nil {
				s.Note = a.lacks(e, g, dir)
			}
		}
		if s.HasDir {
			if err := s.read(e, g, a, dir); err != nil {
				s.Problem = err.Error()
			}
		}
		out = append(out, s)
	}
	return out
}

// read sets the state: installed if adding changes nothing, out of date if
// removing would change something.
func (s *GuardStatus) read(e Env, g Guard, a guardTarget, dir string) error {
	added, err := a.plan(e, g, dir, false)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(added, (*edit).changed) {
		s.State = GuardPresent
		if a.doubt != nil {
			s.Doubt, s.Unsure, err = a.doubt(e, g, dir)
		}
		return err
	}
	removed, err := a.plan(e, g, dir, true)
	if slices.ContainsFunc(removed, (*edit).changed) {
		s.State = GuardOutdated
	}
	return err
}

// plan plans the entries of all agents, or their removal. An agent that is not
// on the machine or has not made its settings folder yet is left out, so that
// it does not keep the others unprotected. The error joins those of the agents that failed.
func (g Guard) plan(e Env, remove bool) ([]*edit, error) {
	var edits []*edit
	var errs []error
	for _, a := range guarded {
		t := agent(a.id)
		dir, err := t.dir(e)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !t.supported(e.GOOS) || !a.present(e, t, dir) {
			continue
		}
		planned, err := a.plan(e, g, dir, remove)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		edits = append(edits, planned...)
	}
	return edits, errors.Join(errs...)
}

// PreviewGuards returns what SetGuards would change. It writes nothing. With an
// error the changes are those of the agents that did not fail.
func PreviewGuards(e Env, g Guard, remove bool) ([]Change, error) {
	edits, err := g.plan(e, remove)
	return changes(edits), err
}

// SetGuards writes the entries, or removes them. Adding changes nothing if an
// agent fails; removing goes on with the others.
func SetGuards(e Env, g Guard, remove bool) ([]Change, error) {
	edits, err := g.plan(e, remove)
	if err != nil && !remove {
		return nil, err
	}
	var done []*edit
	errs := []error{err}
	for _, f := range edits {
		if werr := apply([]*edit{f}); werr != nil {
			errs = append(errs, werr)
			if !remove {
				return nil, errors.Join(werr, undo(done))
			}
			continue
		}
		done = append(done, f)
	}
	return changes(done), errors.Join(errs...)
}

// undo puts back what the files held before they were written.
func undo(done []*edit) error {
	var errs []error
	for _, f := range done {
		if !f.changed() {
			continue
		}
		back, err := readConfig(f.path)
		if err == nil {
			back.data, back.remove = f.old, !f.exists
			err = apply([]*edit{back})
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
