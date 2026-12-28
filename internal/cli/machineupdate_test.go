package cli

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

type updateTarget struct {
	in        remote.Install
	detect    error
	deliver   error
	between   string // the version another client installs while the program is on its way
	delivered []string
}

func (f *updateTarget) Detect(context.Context) (remote.Install, error) { return f.in, f.detect }

func (f *updateTarget) Deliver(_ context.Context, _ remote.Install, d *remote.Delivery, _ func(done, total int64)) error {
	if f.between != "" {
		f.in.Version = f.between
		return errors.New("qcrew there has changed meanwhile")
	}
	if f.deliver != nil {
		return f.deliver
	}
	f.delivered = append(f.delivered, d.Label)
	f.in.Version = d.Label
	return nil
}

func updatesOf(version string, auto bool) *machineUpdates {
	return &machineUpdates{auto: func() bool { return auto }, version: version,
		wanted: func(context.Context, remote.Install) (*remote.Delivery, error) {
			return &remote.Delivery{Label: version}, nil
		}}
}

func TestMachineUpdates(t *testing.T) {
	saved := remote.Machine{ID: "1", Name: "build"}
	left := saved
	left.NoAutoUpdate = true
	managed := func(version string) remote.Install {
		return remote.Install{State: remote.Managed, Version: version, Path: "/home/me/.local/bin/qcrew"}
	}
	foreign := managed("v1.0.0")
	foreign.State = remote.Foreign
	for _, one := range []struct {
		name    string
		in      remote.Install
		off     bool
		machine remote.Machine
		fails   error
		updated bool
		note    string
	}{
		{name: "older", in: managed("v1.0.0"), machine: saved, updated: true},
		{name: "same", in: managed("v2.0.0"), machine: saved},
		{name: "newer", in: managed("v3.0.0"), machine: saved},
		{name: "development build", in: managed("dev"), machine: saved},
		{name: "missing", in: remote.Install{State: remote.Missing}, machine: saved},
		{name: "foreign", in: foreign, machine: saved, note: "was not installed by qcrew"},
		{name: "transfer breaks", in: managed("v1.0.0"), machine: saved, fails: errors.New("the line broke"), note: "the line broke"},
		{name: "left out", in: managed("v1.0.0"), machine: left},
		{name: "setting off", in: managed("v1.0.0"), machine: saved, off: true},
	} {
		t.Run(one.name, func(t *testing.T) {
			u, host := updatesOf("v2.0.0", !one.off), &updateTarget{in: one.in, deliver: one.fails}
			updated, note, err := u.run(t.Context(), host, one.machine)
			if err != nil || updated != one.updated || (note == "") != (one.note == "") || !strings.Contains(note, one.note) {
				t.Fatalf("updated %t, note %q, %v", updated, note, err)
			}
			if got := len(host.delivered) == 1; got != one.updated {
				t.Errorf("delivered %q", host.delivered)
			}
			// The next connection neither tries nor says it again.
			host.deliver = nil
			if updated, note, _ := u.run(t.Context(), host, one.machine); updated || note != "" {
				t.Errorf("again: updated %t, note %q", updated, note)
			}
		})
	}
}

func TestClientsOfTwoVersionsDoNotOverwriteEachOther(t *testing.T) {
	saved := remote.Machine{ID: "1", Name: "build"}
	host := &updateTarget{in: remote.Install{State: remote.Managed, Version: "v1.0.0"}}
	older, newer := updatesOf("v2.0.0", true), updatesOf("v3.0.0", true)
	for _, u := range []*machineUpdates{older, newer, older, newer} {
		if _, note, err := u.run(t.Context(), host, saved); note != "" || err != nil {
			t.Fatalf("note %q, %v", note, err)
		}
	}
	if !slices.Equal(host.delivered, []string{"v2.0.0", "v3.0.0"}) {
		t.Errorf("delivered %q", host.delivered)
	}
	// One that gets there during the transfer is no failure.
	host = &updateTarget{in: remote.Install{State: remote.Managed, Version: "v1.0.0"}, between: "v3.0.0"}
	if updated, note, err := updatesOf("v2.0.0", true).run(t.Context(), host, saved); updated || note != "" || err != nil {
		t.Errorf("updated %t, note %q, %v", updated, note, err)
	}
}

func TestMachineUpdatesNeverAsk(t *testing.T) {
	saved := remote.Machine{ID: "1", Name: "build"}
	host := &updateTarget{detect: &remote.Error{Kind: remote.ErrAuthRequired}}
	if _, _, err := updatesOf("v2.0.0", true).run(t.Context(), host, saved); !errors.Is(err, remote.ErrAuthRequired) {
		t.Errorf("%v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	u := updatesOf("v2.0.0", true)
	host = &updateTarget{in: remote.Install{State: remote.Managed, Version: "v1.0.0"}, deliver: context.Canceled}
	if _, note, err := u.run(ctx, host, saved); note != "" || err == nil || u.settled(saved.ID) {
		t.Errorf("a given up attempt: note %q, %v", note, err)
	}
}
