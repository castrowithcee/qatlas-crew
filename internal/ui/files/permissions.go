package files

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// permittable reports that an entry of the kind has permissions of its own. Only on Windows a link does.
func (a *Area) permittable(kind string) bool { return kind != api.FileKindLink || a.onWindows() }

func (a *Area) onWindows() bool { return a.client.ServerOS() == "windows" }

// askPermissions opens the window for the entries of b that have permissions of their own.
func (a *Area) askPermissions(b batch) {
	if a.onWindows() {
		a.askSecurity(b)
		return
	}
	all := len(b.entries)
	b.entries = slices.DeleteFunc(slices.Clone(b.entries), func(e batched) bool { return !a.permittable(e.kind) })
	switch {
	case !a.client.Can(proto.CapFilesPermissions):
		a.host.Outdated("Changing permissions")
		return
	case all > 0 && len(b.entries) == 0:
		a.tell(b.place, "A link has no permissions of its own.")
		return
	case len(b.entries) > api.MaxPermissionPaths:
		a.tell(b.place, fmt.Sprintf("Select at most %d entries.", api.MaxPermissionPaths))
		return
	case !a.usable(b):
		return
	}
	req := api.FilesPermissionsRead{FilesAt: api.FilesAt{Root: b.root}, Paths: b.paths()}
	direct(a, api.MethodFilesPermissionsRead, req, func(res api.FilesPermissions, err error) {
		why := ""
		if err != nil {
			why = reason(err)
		}
		for _, e := range res.Entries {
			if why == "" {
				why = e.Reason
			}
		}
		if why != "" {
			a.tell(b.place, "Could not read the permissions: "+why+".")
			return
		}
		if a.shown {
			a.host.AskPermissions(a.permissionsForm(b, res))
		}
	})
}

func (a *Area) permissionsForm(b batch, res api.FilesPermissions) ui.PermissionsForm {
	first := res.Entries[0]
	form := ui.PermissionsForm{About: path.Base(b.entries[0].name), Owner: first.Owner, Group: first.Group,
		Several: len(b.entries) > 1}
	if form.Several {
		form.About = fmt.Sprintf("%d entries", len(b.entries))
	}
	form.Folders = slices.ContainsFunc(res.Entries, isFolder)
	started := uint32(0) // the bits of form.Mode that are known
	for _, e := range res.Entries {
		if e.Owner != form.Owner {
			form.Owner = ""
		}
		if e.Group != form.Group {
			form.Group = ""
		}
		form.Foreign = form.Foreign || !e.Own
		form.Special |= e.Mode &^ 0o777
		counts := uint32(0o777)
		if form.Folders && !isFolder(e) {
			counts = 0o666 // the column is for folders
		}
		form.Mode |= e.Mode & counts &^ started
		form.Mixed |= (e.Mode ^ form.Mode) & counts & started
		started |= counts
	}
	if res.Sudo {
		if form.Sudo = "Asks for sudo"; a.sudoOpen() {
			form.Sudo = "Uses sudo"
		}
	}
	c := a.client
	form.Accounts = a.accounts
	form.Send = func(change ui.PermissionsChange, done func(string) bool) {
		s := &permitting{area: a, client: c, batch: b, about: form.About, request: func(sudo bool) (string, any) {
			req := permissionsRequest(b, form, change)
			req.Sudo = sudo
			return api.MethodFilesPermissionsSet, req
		}}
		s.begin(done)
	}
	return form
}

// accounts asks for the users and groups of the machine of the files.
func (a *Area) accounts(done func(users, groups []string)) {
	direct(a, api.MethodFilesPermissionsAccounts, nil, func(res api.FilesAccounts, err error) {
		if err == nil { // without them nothing is suggested
			done(res.Users, res.Groups)
		}
	})
}

// begin starts the change for a window, which done tells how that went.
func (s *permitting) begin(done func(problem string) bool) {
	s.start(func(err error) {
		problem := ""
		if err != nil {
			problem = reason(err) + "."
		}
		if !done(problem) && problem != "" {
			s.failed(problem)
		}
	})
}

func isFolder(e api.EntryPermissions) bool { return e.Kind == api.FileKindDir }

func permissionsRequest(b batch, form ui.PermissionsForm, c ui.PermissionsChange) api.FilesPermissionsSet {
	folders := &api.ModeChange{Set: c.Set, Clear: c.Clear}
	files := folders
	if form.Folders { // the right to open one says nothing about running a file
		files = &api.ModeChange{Set: c.Set &^ 0o111, Clear: c.Clear &^ 0o111}
	}
	return api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: b.root}, Paths: b.paths(), Owner: c.Owner, Group: c.Group,
		Folders: folders, Files: files, Inside: c.Inside}
}

// permitting is a change of permissions, which the server does as a job.
type permitting struct {
	area    *Area
	client  *client.Client
	batch   batch
	about   string
	request func(sudo bool) (method string, args any)
	sudo    bool // it may use that
	say     func(string)
	stopped bool
}

// start calls done once the change has begun, or with why it has not.
func (s *permitting) start(done func(error)) {
	method, args := s.request(s.sudo)
	s.client.Call(method, args, decoded(func(res api.FileJobStarted, err error) {
		done(err)
		if err != nil {
			return
		}
		if s.batch.place.count() > 0 {
			s.batch.place.unselect()
		}
		s.say = s.area.host.Working("Changing permissions", func() {
			s.stopped = true
			s.client.Call(api.MethodFilesJobEnd, api.FileJobRef{Job: res.Job}, func(json.RawMessage, error) {})
		})
		s.follow(res.Job)
	}))
}

// follow reads how far the job is until it ends. The server paces the answers.
func (s *permitting) follow(job string) {
	s.client.Call(api.MethodFilesJobRead, api.FileJobRef{Job: job}, decoded(func(res api.FileJob, err error) {
		switch {
		case err != nil:
			s.say("")
			s.failed("the connection ended, what was changed before stays so.")
		case !res.Done:
			line := "Counting…"
			if res.TotalFiles > 0 {
				line = fmt.Sprintf("%d of %d entries", res.Files, res.TotalFiles)
			}
			s.say(line)
			s.follow(job)
		default:
			s.say("")
			s.ended(res)
		}
	}))
}

func (s *permitting) ended(res api.FileJob) {
	a, p := s.area, s.batch.place
	a.refresh(p)
	switch {
	case s.stopped:
		a.tell(p, "Stopped. What was changed before stays so.")
	case res.NoRights && !s.sudo && s.client == a.client:
		s.withSudo(res)
	case res.Failed || res.LeftCount > 0:
		s.report(res)
	default:
		a.tell(p, s.batch.leftOut())
		a.host.Note("Permissions changed")
	}
}

// withSudo does all of it again with sudo, which changes nothing that is right already.
func (s *permitting) withSudo(res api.FileJob) {
	a := s.area
	what := "File: " + entryPath([]string{s.batch.root}, s.batch.paths()[0])
	if len(s.batch.entries) > 1 {
		what = "Permissions of " + s.about
	}
	a.host.WithSudo(ui.Unlock{
		About: what, Verb: "Apply",
		Wanted: func() bool { return a.shown },
		Run: func(fresh bool) {
			s.sudo = true
			s.start(func(err error) {
				switch {
				case err == nil:
				case !fresh && codeOf(err) == api.CodeSudoClosed:
					a.client.Sudo.Open = false
					s.withSudo(res)
				default:
					s.failed(reason(err) + ".")
				}
			})
		},
		Fail: func(why string) {
			s.report(res)
			if why != "" {
				s.failed(why + ".")
			}
		},
	})
}

// report names what stayed as it was.
func (s *permitting) report(res api.FileJob) {
	title := fmt.Sprintf("%d entries not changed", res.LeftCount)
	if res.LeftCount == 1 {
		title = "Not changed"
	}
	var lines []string
	if res.Failed {
		title, lines = "Not finished", []string{res.Reason}
	}
	for _, l := range res.Left {
		lines = append(lines, l.Name+": "+l.Reason)
	}
	s.area.report(s.batch.place, title, lines)
}

func (s *permitting) failed(why string) { s.area.tell(s.batch.place, "Permissions not changed: "+why) }
