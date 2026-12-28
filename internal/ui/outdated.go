package ui

import (
	"cmp"
	"errors"

	"github.com/castrowithcee/qatlas-kit/tui/icons"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/session"
)

// Every message about something one side cannot do because its version is another one is made here. Whoever
// finds that out only names what is missing.

const (
	outdatedTitle = "Update needed"
	updateThere   = "Update qcrew there"
	updateHere    = "Update qcrew here"
	restartThere  = "Restart it there"
	openDoctor    = "Open Doctor"
)

// NotUpdated says why qcrew on machine was not updated by itself.
func NotUpdated(machine string, why error) string {
	return "qcrew on " + machine + " was not updated, the connection uses what is there: " + why.Error()
}

// ForeignInstall says that qcrew at path on machine is not updated by itself.
func ForeignInstall(machine, path string) string {
	return "qcrew at " + path + " on " + machine + " was not installed by qcrew or its installer. It is left as it " +
		"is, update it the way you installed it."
}

// gap is what a difference of versions blocks, and the one action that closes it.
type gap struct {
	lines  []string // the first one is the warning
	button string   // "" if there is no action, then lines name the way
	act    func(*Model)
}

// outdatedError is why something cannot go to the machine that shows, for code that hands back errors.
type outdatedError struct{ lacks, text string }

func (e outdatedError) Error() string { return e.text }

// refuseFor says why something was not possible, with the update if versions are the reason.
func (m *Model) refuseFor(err error, prefix string) {
	var old outdatedError
	if errors.As(err, &old) {
		m.tellOutdated(m.machine.now.ID, old.lacks)
		return
	}
	m.hintRefused(prefix + err.Error())
}

// tellOutdated says that machine cannot do lacks, or this side cannot, and offers what helps.
func (m *Model) tellOutdated(machine, lacks string) {
	there := ""
	if v, ok := m.viewOf(machine); ok && v.c != nil {
		there = v.c.ServerVersion()
	}
	m.showGap(m.versionGap(machine, lacks, there))
}

func (m *Model) showGap(g gap) {
	lines := textLines(g.lines...)
	lines[0] = m.warnSign() + lines[0]
	d := &dialog{title: outdatedTitle, lines: lines, warns: true, buttons: []string{"Close"},
		picks: []func(*Model){nil}, under: m.pop}
	if g.button != "" {
		d.buttons, d.picks = []string{g.button, "Close"}, []func(*Model){g.act, nil}
	}
	m.show(d)
}

func (m *Model) runningVersion() string {
	if u := m.side.Updates; u != nil && u.Running != "" {
		return u.Running
	}
	return buildinfo.Version
}

// versionGap is the message for lacks, which the server of machine at version there is missing.
func (m *Model) versionGap(machine, lacks, there string) gap {
	v, known := m.viewOf(machine)
	name, own := "", machine == machines.Own && m.side.Host == ""
	if known {
		name = machineName(v.Machine)
	}
	if m.machine.all == nil && m.side.Host != "" {
		name = clean(m.side.Host, false)
	}
	name = cmp.Or(name, "the other side")
	here := m.runningVersion()
	g := gap{lines: []string{lacks + " needs a newer version of qcrew.",
		"Here: " + here + ". Server on " + name + ": " + cmp.Or(clean(there, false), "unknown") + "."}}
	switch {
	case session.Older(there, here):
		m.serverOlder(&g, machine, name, own)
	case session.Older(here, there):
		m.clientOlder(&g)
	default:
		g.lines = append(g.lines, "These versions cannot be compared. Update the older side with 'qcrew update', or the "+
			"way qcrew was installed there.")
	}
	return g
}

func (m *Model) serverOlder(g *gap, machine, name string, own bool) {
	g.lines = append(g.lines, "The server on "+name+" is older.")
	v, ok := m.viewOf(machine)
	switch kept := m.machine.kept[name]; {
	case own:
		m.ownServerOlder(g)
	case kept != "" && ok && m.canSetUp():
		g.lines = append(g.lines, kept, "Restarting the server there ends that.")
		m.onMachineSetup(g, restartThere, machine, v, func(m *Model) { m.setUp(machine, nil, false) })
	case kept != "":
		g.lines = append(g.lines, kept, "'"+m.restartCommand(v)+"' on "+name+" restarts it and ends that.")
	case ok && m.canSetUp():
		m.onMachineSetup(g, updateThere, machine, v, func(m *Model) { m.updateMachine(machine) })
	default:
		g.lines = append(g.lines, "Run 'qcrew update' on "+name+", or update it the way it was installed there, "+
			"then open the session again.")
	}
}

// onMachineSetup offers act for a saved machine, as long as that still is the same one.
func (m *Model) onMachineSetup(g *gap, button, machine string, v *machineView, act func(*Model)) {
	gone := moved(machine, v.Target, v.SSHConfig)
	g.button = button
	g.act = func(m *Model) {
		if !gone(m) {
			act(m)
		}
	}
}

// ownServerOlder has Doctor replace the server here, which opening the session has tried already if it says why not.
func (m *Model) ownServerOlder(g *gap) {
	if m.side.NotRenewed != "" {
		g.lines = append(g.lines, m.side.NotRenewed)
	}
	if m.side.Doctor == nil {
		g.lines = append(g.lines, "Run '"+m.restartCommand(nil)+"' here. Its programs go on.")
		return
	}
	g.button, g.act = openDoctor, (*Model).showDoctor
}

// restartCommand replaces the server of the session on v, or with nil of the one this client opened.
func (m *Model) restartCommand(v *machineView) string {
	name := m.side.Session
	if v != nil && v.Session != "" {
		name = v.Session
	}
	return "qcrew session restart " + clean(cmp.Or(name, session.Default), false)
}

func (m *Model) clientOlder(g *gap) {
	g.lines = append(g.lines, "This qcrew is older.")
	u := m.side.Updates
	if u == nil || u.Look == nil {
		g.lines = append(g.lines, "Update it here the way you installed it.")
		return
	}
	if u.Installable != nil {
		if err := u.Installable(); err != nil {
			g.lines = append(g.lines, clean(err.Error(), false))
			return
		}
	}
	g.button, g.act = updateHere, func(m *Model) {
		u.declines = true
		m.update()
	}
}

// warnSign stands before the line of a warning.
func (m *Model) warnSign() string {
	if sign := m.iconStyles().Icon(icons.Warning); sign != "" {
		return sign + " "
	}
	return ""
}

// cannotReach says why there is no way to the machine of p, with the update if versions are the reason.
func (m *Model) cannotReach(under overlay, title string, p transfer.Place, why string) {
	if why == needsNewer(p.Name) {
		m.tellOutdated(p.Machine, "Copying files")
		return
	}
	m.informOver(under, title, why+".")
}

// tellCopyOutdated offers the update for a transfer that failed because of an older server.
func (m *Model) tellCopyOutdated(j transfer.Job) {
	var old *transfer.Error
	if !errors.As(j.Err, &old) || !errors.Is(j.Err, transfer.ErrOutdated) || !m.free() {
		return
	}
	at := j.Order.From.Machine
	if old.Name == j.Order.To.Name {
		at = j.Order.To.Machine
	}
	lacks := "Copying files"
	if errors.Is(j.Err, transfer.ErrPackOutdated) {
		lacks = "Packing and unpacking files"
	}
	m.tellOutdated(at, lacks)
}
