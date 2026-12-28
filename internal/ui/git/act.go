package git

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// busyJob reports that an action of p is under way, which covers the views.
func (p *place) busyJob() bool { return p.job != nil && p.job.running }

// act sends an action that answers with GitDone. A failure stays on the screen with its output.
func (a *Area) act(p *place, title, method string, params any) {
	if p.busyJob() {
		return
	}
	j := &job{title: title, running: true}
	p.job = j
	ask(a, method, params, func(res api.GitDone, err error) {
		j.running = false
		switch {
		case err != nil:
			j.lines = []string{reason(err)}
		case res.Status == api.ActionFailed:
			j.lines, j.hint = res.Output, res.Hint
		case p.job == j:
			p.job = nil
		}
		a.reread(p)
	})
}

// sync starts a fetch, pull or push and follows its output, which stays until it is closed.
func (a *Area) sync(p *place, title, method string, params any) {
	if p.busyJob() {
		return
	}
	j := &job{title: title, running: true}
	p.job = j
	ask(a, method, params, func(res api.GitStarted, err error) {
		if err != nil {
			a.ended(p, j, reason(err))
			return
		}
		j.id = res.Job
		a.follow(p, j, 0)
	})
}

// follow reads the job until it ends. It goes on while another space is shown.
func (a *Area) follow(p *place, j *job, from int) {
	ask(a, api.MethodGitJobRead, api.GitJobRead{Job: j.id, From: from}, func(res api.GitJob, err error) {
		if err != nil {
			a.ended(p, j, reason(err))
			return
		}
		j.add(res.Lines)
		j.progress = progressText(res.Progress, res.Percent)
		if !res.Done {
			a.follow(p, j, res.Next)
			return
		}
		j.hint, j.title = res.Hint, j.title+": done"
		if res.Failed {
			j.title = j.title[:len(j.title)-len("done")] + "failed"
		}
		a.ended(p, j)
	})
}

func (a *Area) ended(p *place, j *job, why ...string) {
	j.running, j.progress = false, ""
	j.add(why)
	a.reread(p)
}

// cancel asks the server to stop the job.
func (a *Area) cancel(j *job) {
	if j.id != "" {
		a.client.Send(api.MethodGitJobCancel, api.GitJobRef{Job: j.id})
	}
}

// reread asks the shown view of p what changed.
func (a *Area) reread(p *place) {
	if v := a.current(); v != nil && slices.Contains(p.views, v) && a.shown {
		a.refreshShown()
	}
	a.tellOthers()
}
