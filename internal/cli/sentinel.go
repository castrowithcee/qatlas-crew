package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func (c *control) sentinelStatus(m api.Method, cmd *cobra.Command) {
	cmd.Args = cobra.NoArgs
	cmd.Long = m.Summary + ". Sentinel is a guard rail against dangerous commands of agents\n" +
		"in Qatlas Crew, not a security boundary."
	cmd.RunE = func(*cobra.Command, []string) error {
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		var res api.Sentinel
		if err := l.call(m.Name, nil, &res); err != nil {
			return err
		}
		return c.write(sentinelRows(res))
	}
}

func sentinelRows(s api.Sentinel) output.Collection {
	out := output.Collection{Columns: []string{"id", "name", "state", "detail"}}
	row := func(id, name, state, detail string) {
		out.Rows = append(out.Rows, output.Row{"id": id, "name": name, "state": state, "detail": detail})
	}
	state := "off"
	if s.Enabled {
		state = "on"
	}
	if s.Problem != "" {
		state = "unreadable"
	}
	row("sentinel", "Sentinel", state, s.Problem)
	switch detail := s.Node.Path; {
	case s.Node.Problem != "":
		row("node", "Node.js", "unusable", s.Node.Problem)
	case s.Node.Own:
		row("node", "Node.js", s.Node.Version, detail+" (downloaded by qcrew)")
	default:
		row("node", "Node.js", s.Node.Version, detail)
	}
	if d := s.Node.Download; d != nil && d.Running {
		row("download", "Node.js", "downloading", megabytes(*d, s.Node.Release))
	} else if d != nil {
		row("download", "Node.js", "failed", d.Problem)
	}
	for _, a := range s.Agents {
		state := "not protected"
		switch {
		case a.Protected:
			state = "protected"
		case a.Unknown:
			state = "not confirmed"
		}
		detail := a.Reason
		if detail != "" && a.Note != "" {
			detail += ". "
		}
		row(a.ID, a.Name, state, detail+a.Note)
	}
	ruleRows(s.Rules, row)
	return out
}

// sentinelSwitch switches on or off: it shows the files first, and changes them only after a yes. Without a file
// to change there is nothing to ask.
func (c *control) sentinelSwitch(m api.Method, cmd *cobra.Command) {
	off := m.Name == api.MethodSentinelDisable
	cmd.Args = cobra.NoArgs
	cmd.Long = m.Summary + ". The files that change are shown first. Without a terminal to ask in,\n" +
		"no file changes unless --yes is given."
	gate := c.program.AddGate(cmd, cobracli.Gates{Question: true})
	cmd.RunE = func(*cobra.Command, []string) error {
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		var plan api.IntegrationFiles
		if err := l.call(api.MethodSentinelPreview, api.SentinelPlan{Off: off}, &plan); err != nil {
			if !off {
				c.hintDownload(l)
			}
			return err
		}
		if !off {
			c.showNotes(l)
		}
		change := func() error {
			var done api.IntegrationFiles
			if err := l.call(m.Name, nil, &done); err != nil {
				return err
			}
			return c.write(integrationFiles(done.Files))
		}
		if len(plan.Files) == 0 {
			fmt.Fprintln(c.stderr, "No file changes.")
			return change()
		}
		c.showPlan(plan)
		question := "Change these files? A settings file is copied before it is changed."
		return gate.Run(cobracli.Request{Question: question}, change)
	}
}

// showNotes says what to know about the agents of the machine before they are protected.
func (c *control) showNotes(l *link) {
	var s api.Sentinel
	if l.call(api.MethodSentinelStatus, nil, &s) != nil {
		return
	}
	for _, a := range s.Agents {
		if a.Found && a.Note != "" {
			fmt.Fprintln(c.stderr, a.Note)
		}
	}
}

// hintDownload names the command that downloads Node.js, where it is what is missing. Switching on never does.
func (c *control) hintDownload(l *link) {
	var s api.Sentinel
	if l.call(api.MethodSentinelStatus, nil, &s) == nil && s.Node.Problem != "" && s.Node.Release != nil {
		fmt.Fprintln(c.stderr, "'qcrew sentinel download' downloads Node.js after asking.")
	}
}

func megabytes(d api.SentinelDownload, r *api.SentinelRelease) string {
	total := d.Total
	if total < 0 && r != nil {
		total = r.Size
	}
	return fmt.Sprintf("%d of %d MB", api.Megabytes(d.Done), api.Megabytes(total))
}

// sentinelDownload shows what it would download and asks, and then follows the download to its end.
func (c *control) sentinelDownload(m api.Method, cmd *cobra.Command) {
	cmd.Args = cobra.NoArgs
	cmd.Long = m.Summary + " into the folder of Qatlas Crew, without root and without any other\n" +
		"change to the system. Version, size, source and folder are shown first. Without a terminal to ask in,\n" +
		"nothing is downloaded unless --yes is given. The download goes on if this command is stopped."
	gate := c.program.AddGate(cmd, cobracli.Gates{Question: true})
	cmd.RunE = func(*cobra.Command, []string) error {
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		var s api.Sentinel
		if err := l.call(api.MethodSentinelStatus, nil, &s); err != nil {
			return err
		}
		r := s.Node.Release
		switch {
		case s.Node.Problem == "" && (!s.Node.Own || strings.TrimPrefix(s.Node.Version, "v") == versionOf(r)):
			fmt.Fprintln(c.stderr, "Node.js is there, nothing to download.")
			return c.write(sentinelRows(s))
		case r == nil:
			return errors.New("there is no download for this system, install Node.js 22 or newer yourself")
		}
		fmt.Fprintf(c.stderr, "Node.js %s, %d MB\nSource: %s\nFolder: %s\n", printable(r.Version),
			api.Megabytes(r.Size), printable(r.URL), printable(r.Dir))
		question := "Download Node.js " + printable(r.Version) + "? Nothing else on the system changes."
		return gate.Run(cobracli.Request{Question: question}, func() error { return c.followDownload(l, *r) })
	}
}

func versionOf(r *api.SentinelRelease) string {
	if r == nil {
		return ""
	}
	return r.Version
}

// followDownload starts the download and reports each tenth of it.
func (c *control) followDownload(l *link, r api.SentinelRelease) error {
	var d api.SentinelDownload
	err := l.call(api.MethodSentinelNodeDownload, api.SentinelNodeConsent{Version: r.Version}, &d)
	for tenth := int64(0); err == nil && d.Running; {
		if now := d.Done * 10 / max(r.Size, 1); now > tenth {
			tenth = now
			fmt.Fprintln(c.stderr, "Downloading, "+megabytes(d, &r))
		}
		var next api.SentinelDownload // an answer leaves out what is false or empty
		err = l.call(api.MethodSentinelNodeRead, nil, &next)
		d = next
	}
	switch {
	case err != nil:
		return err
	case d.Problem != "":
		return errors.New(printable(d.Problem))
	}
	var s api.Sentinel
	if err := l.call(api.MethodSentinelStatus, nil, &s); err != nil {
		return err
	}
	return c.write(sentinelRows(s))
}
