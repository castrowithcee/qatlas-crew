package cli

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/remote/setup"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// updateTimeout bounds what an update adds to connecting.
const updateTimeout = 5 * time.Minute

// updateHost is another machine whose qcrew can be updated, as remote.SSH reaches it.
type updateHost interface {
	Detect(ctx context.Context) (remote.Install, error)
	Deliver(ctx context.Context, in remote.Install, d *remote.Delivery, progress func(done, total int64)) error
}

// machineUpdates brings saved machines with an older qcrew up to the version of this client, without asking. Its
// methods may be called from any goroutine.
type machineUpdates struct {
	auto    func() bool // whether the settings here have automatic updates on
	version string      // of this client
	wanted  func(ctx context.Context, in remote.Install) (*remote.Delivery, error)

	mu sync.Mutex
	// done are the machines about which there is nothing more to try or to say.
	done map[string]bool
}

// autoUpdates reads from settings, nil for none, whether machines are updated by themselves.
func autoUpdates(settings func() config.Config) func() bool {
	return func() bool { return settings != nil && settings().AutoUpdates() }
}

func newMachineUpdates(auto func() bool) *machineUpdates {
	return &machineUpdates{auto: auto, version: buildinfo.Version, wanted: setup.Wanted}
}

// run is for the goroutine that is about to connect to the machine to. updated says that another program is in place
// there now, and note what to tell the user once. An error means that connecting would fail the same way.
func (u *machineUpdates) run(ctx context.Context, host updateHost, to remote.Machine) (updated bool, note string, err error) {
	if to.NoAutoUpdate || !u.auto() || u.settled(to.ID) {
		return false, "", nil
	}
	limited, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()
	in, err := host.Detect(limited)
	if err != nil {
		if unreachable(err) {
			return false, "", err
		}
		return false, "", nil // the connection says what is wrong
	}
	// Never older than what is there, and nothing where the two cannot be compared.
	if in.State == remote.Missing || !session.Older(in.Version, u.version) {
		return false, "", nil
	}
	if in.State == remote.Foreign {
		u.settle(to.ID)
		return false, ui.ForeignInstall(to.Name, in.Path), nil
	}
	d, err := u.wanted(limited, in)
	if err == nil {
		if d == nil {
			return false, "", nil
		}
		err = host.Deliver(limited, in, d, nil)
	}
	switch {
	case err == nil:
		return true, "", nil
	case ctx.Err() != nil: // the attempt was given up, which says nothing about the update
		return false, "", ctx.Err()
	}
	// Another connection may have updated it meanwhile.
	if now, again := host.Detect(ctx); again == nil && !session.Older(now.Version, u.version) {
		return false, "", nil
	}
	u.settle(to.ID)
	return false, ui.NotUpdated(to.Name, err), nil
}

// unreachable reports whether there is no way to the machine at all, which a second try would only say again.
func unreachable(err error) bool {
	return errors.Is(err, remote.ErrAuthRequired) || errors.Is(err, remote.ErrHostKeyUnknown) ||
		errors.Is(err, remote.ErrHostKeyChanged) || errors.Is(err, remote.ErrUnreachable)
}

func (u *machineUpdates) settled(id string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.done[id]
}

func (u *machineUpdates) settle(id string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.done == nil {
		u.done = map[string]bool{}
	}
	u.done[id] = true
}
