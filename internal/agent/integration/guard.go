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

// guarded are the agents that can have the entry, and where it goes.
var guarded = []struct{ id, file, event string }{
	{id: "claude", file: "settings.json", event: "PreToolUse"},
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
}

// guardMark is in every command that was written for a Guard.
const guardMark = "qcrew-sentinel-hook"

// guardFailed is what the agent reads if qcrew cannot be run inside of Crew.
const guardFailed = "Qatlas Crew Sentinel blocked this call because qcrew did not run. Tell the user, " +
	"who can turn Sentinel off in Settings, Sentinel, or with qcrew sentinel off."

// guardCommand lets everything through outside of Crew, without looking for
// qcrew. Inside, a qcrew that cannot run ends with 2, which denies.
func guardCommand(goos, argument, id string) string {
	if goos != "windows" {
		return `[ -n "$QCREW_PANE_ID" ] && [ -n "$QCREW_SESSION" ] || exit 0; ` +
			`bin=$QCREW_BIN_PATH; [ -x "$bin" ] || bin=qcrew; ` +
			`"$bin" ` + argument + " " + id + ` || { echo "` + guardFailed + `" >&2; exit 2; } # ` + guardMark
	}
	// Encoded, so that Git Bash and PowerShell read the same. The streams are
	// copied as bytes, and input that qcrew does not read is no failure.
	return encodePowershell(strings.Join([]string{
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
		"[Console]::Error.WriteLine('" + guardFailed + "')",
		"exit 2",
	}, "\n"))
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

func (g Guard) spec(goos, event, id string) hookSpec {
	command := guardCommand(goos, g.Command, id)
	// No matcher: the check looks at paths of file tools too, not only at commands.
	group := hookGroup{Hooks: []hookEntry{{
		Type: "command", Command: command, Timeout: int(g.Timeout / time.Second), OnFailure: "block",
	}}}
	return hookSpec{events: []string{event}, command: command, mine: ownGuard, item: group, grouped: true}
}

func agent(id string) target {
	return targets[slices.IndexFunc(targets, func(t target) bool { return t.id == id })]
}

// GuardStatuses returns every agent that can have the entry.
func GuardStatuses(e Env, g Guard) []GuardStatus {
	var out []GuardStatus
	for _, a := range guarded {
		t := agent(a.id)
		s := GuardStatus{ID: t.id, Name: t.name, State: GuardMissing}
		dir, err := t.dir(e)
		if err != nil {
			s.Problem = err.Error()
			out = append(out, s)
			continue
		}
		info, err := os.Stat(dir)
		s.Dir, s.Found, s.HasDir = dir, t.found(e, dir), err == nil && info.IsDir()
		if err := s.read(filepath.Join(dir, a.file), g.spec(e.GOOS, a.event, a.id)); err != nil {
			s.Problem = err.Error()
		}
		out = append(out, s)
	}
	return out
}

func (s *GuardStatus) read(path string, spec hookSpec) error {
	f, err := readScript(path)
	if err != nil || !f.exists {
		return err
	}
	data := strings.TrimPrefix(string(f.old), string(byteOrderMark))
	d, err := readHooks([]byte(data), spec)
	if err != nil {
		return errors.New(path + ": " + err.Error())
	}
	switch {
	case d.installed(spec):
		s.State = GuardPresent
	case len(d.own(spec)) > 0:
		s.State = GuardOutdated
	}
	return nil
}

// plan plans the entries of all agents, or their removal. An agent that is not
// on the machine is left out. The error joins those of the agents that failed.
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
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			// As with the integration, an agent has to have made its folder.
			if !remove && t.found(e, dir) {
				errs = append(errs, errors.New(t.name+" settings folder not found at "+dir+
					"; install and start "+t.name+" first"))
			}
			continue
		}
		f, err := planHooks(filepath.Join(dir, a.file), g.spec(e.GOOS, a.event, a.id), remove)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		edits = append(edits, f)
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
	if !remove {
		// shortcut: one agent has one file; with several, a failed write leaves
		// those before it, undo them when a second agent is added.
		if err := apply(edits); err != nil {
			return nil, err
		}
		return changes(edits), nil
	}
	var done []*edit
	errs := []error{err}
	for _, f := range edits {
		if werr := apply([]*edit{f}); werr != nil {
			errs = append(errs, werr)
			continue
		}
		done = append(done, f)
	}
	return changes(done), errors.Join(errs...)
}
