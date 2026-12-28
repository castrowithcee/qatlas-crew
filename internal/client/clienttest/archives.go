package clienttest

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// downloadRoot holds the archives of downloads.
const downloadRoot = "/cache"

// Jobs imitates the jobs of a machine that pack and unpack. An archive is a file that names what it holds.
type Jobs struct {
	// End is how every job ends. Its Done, Root and Path are set for it. With Failed set nothing is made.
	End api.FileJob
	// Busy keeps jobs from ending.
	Busy bool

	calls []string
	made  map[string]string // the path of each job, by its id
	roots map[string]string
}

// Calls are the jobs that were started, read once and ended, in order: "pack NAMES NAME FORMAT", "unpack PATH",
// "download NAMES NAME" and "end ID".
func (f *Files) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.Jobs.calls)
}

// SetBusy keeps jobs from ending, or lets them.
func (f *Files) SetBusy(busy bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Jobs.Busy = busy
}

func (f *Files) serveJobs(s *Server) {
	if f.Jobs == nil {
		for _, method := range []string{api.MethodFilesPack, api.MethodFilesUnpack, api.MethodFilesPackDownload} {
			s.Refuse(method, api.CodeUnknownMethod)
		}
		return
	}
	s.Answer(api.MethodFilesPack, serving(f, func(p api.FilesPack) any {
		return f.start("pack "+strings.Join(p.Names, ",")+" "+p.Name+" "+p.Format, f.root(p.FilesAt),
			path.Join(p.Path, p.Name+"."+p.Format), strings.Join(p.Names, ","))
	}))
	s.Answer(api.MethodFilesPackDownload, serving(f, func(p api.FilesPack) any {
		root := downloadRoot + "/" + strconv.Itoa(len(f.Jobs.calls))
		f.all[root] = Folder
		return f.start("download "+strings.Join(p.Names, ",")+" "+p.Name, root, p.Name+".zip", strings.Join(p.Names, ","))
	}))
	s.Answer(api.MethodFilesUnpack, serving(f, func(p api.FilesAt) any {
		stem, _, _ := strings.Cut(p.Path, ".")
		return f.start("unpack "+p.Path, f.root(p), stem, Folder)
	}))
	s.Answer(api.MethodFilesJobRead, serving(f, func(p api.FileJobRef) any {
		if f.Jobs.Busy {
			return api.FileJob{Files: 1, TotalFiles: 4, Bytes: 25, TotalBytes: 100}
		}
		out := f.Jobs.End
		out.Done = true
		if !out.Failed {
			out.Root, out.Path = f.Jobs.roots[p.Job], f.Jobs.made[p.Job]
		}
		return out
	}))
	s.Answer(api.MethodFilesJobEnd, serving(f, func(p api.FileJobRef) any {
		f.Jobs.calls = append(f.Jobs.calls, "end "+p.Job)
		if root := f.Jobs.roots[p.Job]; strings.HasPrefix(root, downloadRoot) {
			delete(f.all, path.Join(root, f.Jobs.made[p.Job]))
			delete(f.all, root)
		}
		return struct{}{}
	}))
}

// start begins a job that makes content at p below root. The caller holds mu.
func (f *Files) start(call, root, p, content string) any {
	j := f.Jobs
	if j.made == nil {
		j.made, j.roots = map[string]string{}, map[string]string{}
	}
	j.calls = append(j.calls, call)
	id := strconv.Itoa(len(j.calls))
	j.made[id], j.roots[id] = p, root
	if !j.End.Failed {
		f.all[path.Join(root, p)] = content
	}
	return api.FileJobStarted{Job: id}
}
