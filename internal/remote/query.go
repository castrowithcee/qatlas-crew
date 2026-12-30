package remote

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/session"
)

const (
	// maxAnswer is how much of an answer of the target is read.
	maxAnswer = 64 << 10
	// queryTimeout is how long a question to the target may take.
	queryTimeout = 20 * time.Second
)

// ask runs a command on the target and returns the start of what it writes. It
// never asks for anything, starts no server and gives up after queryTimeout.
func (s SSH) ask(ctx context.Context, c commandLine) (out string, err error) {
	err = s.understood(c, func(line string) error {
		out, err = s.askWith(ctx, line)
		return err
	})
	return out, err
}

func (s SSH) askWith(ctx context.Context, line string) (string, error) {
	timeout := cmp.Or(s.Timeout, queryTimeout)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out := head{max: maxAnswer}
	err := s.run(ctx, line, nil, &out)
	var e *Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		err = &Error{Target: s.Target, Config: s.Config, Program: s.Program, Kind: ErrUnreachable, Status: -1, Detail: "no answer within " + timeout.String()}
	case errors.As(err, &e) && e.Kind == ErrFailed &&
		(e.Status == exitNotFound || strings.Contains(e.Detail, `unknown command "`+BridgeCommand+`"`)):
		e.Kind = ErrNotInstalled
	}
	return out.String(), err
}

// Running says whether the server of a session runs on the target.
func (s SSH) Running(ctx context.Context, sessionName string) (bool, error) {
	if _, err := session.Open(s.Layout, sessionName); err != nil { // the name goes into a shell command
		return false, err
	}
	out, err := s.ask(ctx, qcrewLine(BridgeCommand+" "+sessionName+" "+StateArgument))
	return strings.TrimSpace(out) == stateRunning, err
}

// Sessions returns the names of the sessions that run on the target.
func (s SSH) Sessions(ctx context.Context) ([]string, error) {
	out, err := s.ask(ctx, qcrewLine("session list"))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || f[1] != stateRunning {
			continue
		}
		if _, err := session.Open(s.Layout, f[0]); err == nil {
			names = append(names, f[0])
		}
	}
	return names, nil
}

// Settings returns the settings file of qcrew on the target, empty without one.
func (s SSH) Settings(ctx context.Context) ([]byte, error) {
	out, err := s.ask(ctx, commandLine{
		answering(`f="${QCREW_HOME:-$HOME/.qatlas/crew}/config.yaml"; if [ -f "$f" ]; then cat "$f"; fi`),
		powershell(sayReady + `$f=$env:QCREW_HOME;if(!$f){$f="$env:USERPROFILE\.qatlas\crew"};$f+='\config.yaml'
if([IO.File]::Exists($f)){$b=[IO.File]::ReadAllBytes($f);$out.Write($b,0,$b.Length);$out.Flush()}`),
	})
	if err == nil && len(out) == maxAnswer {
		err = fmt.Errorf("%s: the settings file there is too large", s.Target)
	}
	return []byte(out), err
}

// Host is the host of an SSH target, without user and port.
func Host(target string) string {
	authority, url := strings.CutPrefix(target, "ssh://")
	if url {
		authority = strings.TrimRight(authority, "/")
	}
	host := authority[strings.LastIndexByte(authority, '@')+1:]
	if !url {
		return host
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return strings.Trim(host, "[]")
}
