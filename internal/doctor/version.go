package doctor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// ServerState is how the server of a session stands.
type ServerState int

// The states of a Server.
const (
	ServerRunning      ServerState = iota // Version is set
	ServerInterrupted                     // the programs run without it
	ServerOtherVersion                    // it speaks another protocol
	ServerUnknown                         // it could not be asked
)

// Server is the server of one session on this machine.
type Server struct {
	Session string
	State   ServerState
	Version string
}

func localSessions(ctx context.Context, l store.Layout) ([]Server, error) {
	all, err := session.List(l)
	if err != nil {
		return nil, err
	}
	var out []Server
	for _, info := range all {
		if !info.Running && !info.Orphaned {
			continue
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		one := Server{Session: info.Name, State: ServerInterrupted}
		if info.Running {
			one = askServer(l, info.Name)
		}
		out = append(out, one)
	}
	return out, nil
}

func askServer(l store.Layout, name string) Server {
	out := Server{Session: name, State: ServerUnknown}
	s, err := session.Open(l, name)
	if err != nil {
		return out
	}
	conn, err := s.Connect()
	switch {
	case errors.Is(err, session.ErrOtherVersion):
		out.State = ServerOtherVersion
	case err == nil:
		out.State, out.Version = ServerRunning, conn.Agreed().Peer
		_ = conn.Close()
	}
	return out
}

func renew(l store.Layout, name string) error {
	s, err := session.Open(l, name)
	if err != nil {
		return err
	}
	_, err = s.Renew()
	return err
}

func (d Deps) checkServers(ctx context.Context) ([]kit.Finding, error) {
	ctx, cancel := context.WithTimeout(ctx, d.SessionTimeout)
	defer cancel()
	type answer struct {
		all []Server
		err error
	}
	done := make(chan answer, 1)
	go func() {
		all, err := d.Sessions(ctx)
		done <- answer{all, err}
	}()
	var got answer
	select {
	case got = <-done:
	case <-ctx.Done():
		return sessionsUnknown("the sessions did not answer in time"), nil
	}
	if got.err != nil {
		return sessionsUnknown("qcrew cannot read the sessions"), nil
	}
	var out []kit.Finding
	for _, s := range got.all {
		out = append(out, d.server(s))
	}
	return out, nil
}

// sessionID is the part of a finding ID that stands for a session.
func sessionID(name string) string {
	sum := sha256.Sum256([]byte(name))
	return "s" + hex.EncodeToString(sum[:4])
}

func (d Deps) server(s Server) kit.Finding {
	f := kit.Finding{ID: "server." + sessionID(s.Session), Subject: "session " + clean(s.Session),
		Severity: kit.SeverityOK}
	restart := "qcrew session restart " + s.Session
	switch {
	case s.State == ServerInterrupted:
		f.Severity, f.Cause = kit.SeverityError, "its programs run without a server"
		f.NextStep = "Run '" + restart + "', which keeps the programs."
	case s.State == ServerOtherVersion:
		f.Severity, f.Cause = kit.SeverityError, "its server and this qcrew are too different to talk"
		f.NextStep = "If this qcrew is the newer one, run '" + restart + "', which keeps the programs. Otherwise update this one."
	case s.State == ServerUnknown:
		f.Severity, f.Reason = kit.SeverityUnchecked, "its server does not answer"
		f.NextStep = "Run 'qcrew session attach " + s.Session + "'. If it opens, all is well. If not, see the log of the session."
	case session.Older(s.Version, d.Version):
		f.Severity, f.Cause = kit.SeverityWarning, fmt.Sprintf("its server is %s, this program is %s", clean(s.Version), d.Version)
		f.NextStep = "Run '" + restart + "', which keeps the programs."
		name, renewServer := s.Session, d.Renew
		f.Repair = &kit.Repair{
			Summary: "Replace the older server of session " + clean(name) + ", its programs go on",
			Display: []string{restart},
			Run:     func(context.Context) error { return renewServer(name) },
		}
	case session.Older(d.Version, s.Version):
		f.Severity, f.Cause = kit.SeverityWarning, fmt.Sprintf("its server is %s, newer than this program (%s)", clean(s.Version), d.Version)
		f.NextStep = "Start the newer qcrew, or update this one with 'qcrew update'."
	case s.Version != d.Version:
		f.Severity, f.Cause = kit.SeverityInfo, fmt.Sprintf("its server is %s, this program is %s", clean(s.Version), d.Version)
		f.NextStep = "Nothing to do. Run '" + restart + "' if the server should run this version."
	}
	return f
}

func sessionsUnknown(reason string) []kit.Finding {
	return unchecked("servers of the sessions", reason,
		"Run 'qcrew session list'. If it lists your sessions, all is well.")
}

// inPath returns every executable called name in the PATH of environ, each file once.
func inPath(goos string, environ []string, name string) (found []string, searched bool) {
	names := []string{name}
	if goos == "windows" {
		names = []string{name + ".exe", name + ".cmd", name + ".bat"}
	}
	var seen []os.FileInfo
	for _, dir := range filepath.SplitList(envValue(goos, environ, "PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		searched = true
		for _, n := range names {
			path := filepath.Join(dir, n)
			info, err := os.Stat(path)
			if err != nil || !info.Mode().IsRegular() || goos != "windows" && info.Mode().Perm()&0o111 == 0 {
				continue
			}
			if !slices.ContainsFunc(seen, func(o os.FileInfo) bool { return os.SameFile(o, info) }) {
				seen, found = append(seen, info), append(found, path)
			}
		}
	}
	return found, searched
}

func envValue(goos string, environ []string, name string) string {
	value := ""
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if ok && (k == name || goos == "windows" && strings.EqualFold(k, name)) {
			value = v
		}
	}
	return value
}

func (d Deps) checkPrograms() []kit.Finding {
	subject := "qcrew " + d.Version
	found, searched := inPath(d.GOOS, d.Environ, "qcrew")
	switch {
	case !searched:
		one := "which -a qcrew"
		if d.GOOS == "windows" {
			one = "where qcrew"
		}
		return unchecked(subject, "qcrew cannot search for other copies, PATH is empty",
			"Run '"+one+"' in a terminal. One path means all is well.")
	case len(found) < 2:
		return ok(subject)
	}
	shown := make([]string, 0, len(found))
	for _, p := range found[:min(len(found), 5)] {
		shown = append(shown, clean(p))
	}
	next := "Remove all but one of them, or put the one you want first in PATH."
	if d.Program != "" {
		next += " This one runs from " + clean(d.Program) + "."
	}
	return problem(kit.SeverityWarning, subject, "PATH holds several qcrew: "+strings.Join(shown, ", "), next)
}
