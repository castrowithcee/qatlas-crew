package session

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/pty/holder"
)

// HolderCommand is the first argument of the program when it is to hold the
// programs of a session. The second one is the name of the session.
const HolderCommand = "holder"

const (
	// holderTimeout is how long the holder may take until it answers. It
	// leaves the server time to answer its client.
	holderTimeout = startTimeout * 2 / 3
	// holderIdle is how long the holder waits for a server while it has no
	// programs.
	holderIdle = time.Minute
	// holderPatience is how long an answer may be missing from a holder that
	// starts or ends.
	holderPatience = time.Second
)

// holderLock is held by the holder as long as it lives. The name cannot be
// that of the lock of another session.
func (s *Session) holderLock() string {
	return filepath.Join(s.layout.Run(), shortHash(s.name)+".holder")
}

// Hold makes this process the holder of the session until ctx or the session
// ends. It returns ErrRunning if the session has one already. The session
// stays taken until this process ends, so call Hold last.
func (s *Session) Hold(ctx context.Context) error {
	if err := s.layout.Ensure(); err != nil {
		return err
	}
	log, err := s.openLog()
	if err != nil {
		return err
	}
	log = log.With("role", HolderCommand)
	addr, err := s.address(HolderCommand)
	if err != nil {
		return err
	}
	lock, l, err := s.claim(s.holderLock(), addr, func() bool {
		c, err := holder.Connect(addr, buildinfo.Version)
		if err == nil {
			c.Close()
		}
		return err == nil || errors.Is(err, holder.ErrVersion)
	})
	switch {
	case errors.Is(err, ErrRunning):
		log.Info("another holder runs already")
		return err
	case err == nil:
		log.Info("holding")
		err = holder.Serve(ctx, l, holder.HostOptions{IdleTimeout: holderIdle, Version: buildinfo.Version, Log: log})
	}
	log.Info("holder ended", "err", err)
	runtime.KeepAlive(lock)
	return err
}

// Holder connects to the holder of the session, and starts it if none runs.
// Only the server of the session calls it.
func (s *Session) Holder() (*holder.Client, error) {
	addr, err := s.address(HolderCommand)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(holderTimeout)
	var p *process
	defer func() { p.letGo() }()
	for {
		c, err := holder.Connect(addr, buildinfo.Version)
		if err == nil {
			return c, nil
		}
		if errors.Is(err, holder.ErrVersion) {
			return nil, s.explainHolder(err)
		}
		if time.Now().After(deadline) {
			if p != nil {
				p.kill() // it has no programs yet
			}
			return nil, fmt.Errorf("the holder of session %q was not ready within %s (%w)", s.name, holderTimeout, err)
		}
		if p, err = s.launchOnce(p, HolderCommand, launchHolder); err != nil {
			return nil, err
		}
		time.Sleep(pollInterval)
	}
}

func (s *Session) explainHolder(err error) error {
	return fmt.Errorf("session %q: another version of qcrew holds its programs (%w). They go on. "+
		"Use the qcrew that started them, or end %s, which also ends the programs",
		s.name, err, describeHolder(s.holderLock()))
}

// connectHolder connects to the holder if one runs. Both results are nil
// without one.
func (s *Session) connectHolder() (*holder.Client, error) {
	held, err := isLocked(s.holderLock())
	if err != nil || !held {
		return nil, err
	}
	addr, err := s.address(HolderCommand)
	if err != nil {
		return nil, err
	}
	c, err := holder.Connect(addr, buildinfo.Version)
	if errors.Is(err, holder.ErrVersion) {
		err = s.explainHolder(err)
	}
	return c, err
}

// checkHolder fails if the programs of the session belong to a holder that
// this version cannot talk to. No second one may start next to it.
func (s *Session) checkHolder() error {
	c, err := s.connectHolder()
	if c != nil {
		c.Close()
	}
	if errors.Is(err, holder.ErrVersion) {
		return err
	}
	return nil // one that is starting or ending is no obstacle
}

// HoldsPrograms reports whether programs of the session run, with or without a
// server.
func (s *Session) HoldsPrograms() bool {
	// A holder that is starting or ending does not answer for a moment.
	for end := time.Now().Add(holderPatience); ; time.Sleep(pollInterval) {
		c, err := s.connectHolder()
		if c != nil {
			defer c.Close()
			programs, err := c.List()
			return err != nil || slices.ContainsFunc(programs, func(p holder.Program) bool { return !p.Ended })
		}
		if err == nil {
			return false
		}
		if errors.Is(err, holder.ErrVersion) || time.Now().After(end) {
			return true // rather too many than one overlooked
		}
	}
}

// stopHolder ends the holder with all programs and returns when its process is
// gone. The caller has the lock of the server.
func (s *Session) stopHolder(deadline time.Time) error {
	for {
		held, err := isLocked(s.holderLock())
		if err != nil || !held {
			return err
		}
		c, err := s.connectHolder()
		if c != nil {
			limit := time.AfterFunc(time.Until(deadline), c.Close)
			err = c.Stop()
			limit.Stop()
			c.Close()
		}
		if errors.Is(err, holder.ErrVersion) {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the programs of session %q did not end in time (%v). End %s",
				s.name, err, describeHolder(s.holderLock()))
		}
		time.Sleep(pollInterval)
	}
}
