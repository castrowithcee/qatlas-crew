package files

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
)

// strict is a server whose user may not touch the entries of root, nor what they hold. Its fields are changed only
// between answers.
type strict struct {
	*sudoFixture
	j      *journal
	root   map[string]bool
	hidden map[string]bool // folders that only root may list
	did    map[string]bool // undo names of changes that took sudo
	ends   string          // sudo ends before this entry
	old    bool            // it knows nothing of sudo for these methods
	asked  []request       // about entries, in turn
}

type request struct {
	method, undo string
	paths        []string
	sudo         bool
}

type fields = map[string]any

func strictly(t *testing.T, keep string, root ...string) *strict {
	return strictlyOn(t, sudoOn(t, demo(), 40, keep, false), root...)
}

func strictlyOn(t *testing.T, f *sudoFixture, root ...string) *strict {
	t.Helper()
	s := &strict{sudoFixture: f, j: journaled(f.fixture), root: map[string]bool{}, hidden: map[string]bool{}, did: map[string]bool{}}
	for _, one := range root {
		s.root[one] = true
	}
	renaming(f.fixture, f.disk)
	for _, method := range []string{api.MethodFilesCreate, api.MethodFilesRename} {
		f.server.Around(method, func(was clienttest.Answer) clienttest.Answer { return s.single(method, was) })
	}
	for method, list := range map[string]string{api.MethodFilesMove: "paths", api.MethodFilesTrash: "paths",
		api.MethodFilesRemoveMany: "paths", api.MethodFilesRenameMany: "entries"} {
		f.server.Around(method, func(was clienttest.Answer) clienttest.Answer { return s.many(method, list, was) })
	}
	f.server.Around(api.MethodFilesUndo, func(was clienttest.Answer) clienttest.Answer {
		return func(raw json.RawMessage) (any, string) {
			p := decode[api.FilesUndo](raw)
			if s.did[p.Undo] {
				if code := s.sudo.refuse(p.Sudo); code != "" {
					return nil, code
				}
			}
			return was(raw)
		}
	})
	f.server.Answer(api.MethodFilesList, func(raw json.RawMessage) (any, string) {
		p := decode[api.FilesList](raw)
		if !s.hidden[p.Path] {
			return f.disk.list(raw)
		}
		if code := s.sudo.refuse(p.Sudo); code != "" {
			return nil, code
		}
		out, code := f.disk.list(raw)
		if l, ok := out.(api.FileList); ok {
			l.Sudo = true
			out = l
			if l.Next > 0 { // the same action goes on
				s.sudo.open = true
			}
		}
		return out, code
	})
	return s
}

func (s *strict) lacks(path string) bool {
	for ; path != ""; path = parentKey(path) {
		if s.root[path] {
			return true
		}
	}
	return false
}

func (s *strict) single(method string, answer clienttest.Answer) clienttest.Answer {
	return func(raw json.RawMessage) (any, string) {
		p := decode[struct {
			Path string
			Sudo bool
		}](raw)
		s.asked = append(s.asked, request{method: method, paths: []string{p.Path}, sudo: p.Sudo})
		rooted := s.lacks(p.Path)
		if rooted && s.old {
			return nil, api.CodeInvalid
		}
		if rooted {
			if code := s.sudo.refuse(p.Sudo); code != "" {
				return nil, code
			}
		}
		out, code := answer(raw)
		s.did[decode[struct{ Undo string }](mustJSON(out)).Undo] = rooted
		return out, code
	}
}

func mustJSON(v any) json.RawMessage { raw, _ := json.Marshal(v); return raw }

// sorted takes a request about several entries apart: those it may do, whether some of them are of root, and why others
// are refused, by their index.
func (s *strict) sorted(method, list string, p fields) (q request, may []any, rooted bool, refused map[int]string) {
	q = request{method: method}
	q.sudo, _ = p["sudo"].(bool)
	q.undo, _ = p["undo"].(string)
	refused = map[int]string{}
	for i, one := range p[list].([]any) {
		path, plain := one.(string)
		if !plain {
			path = one.(fields)["path"].(string)
		}
		q.paths = append(q.paths, path)
		lacks := s.lacks(path)
		switch {
		case lacks && !q.sudo:
			refused[i] = "no permission"
		case path == s.ends:
			refused[i] = "sudo ended before everything was done"
		default:
			may, rooted = append(may, one), rooted || lacks
		}
	}
	return q, may, rooted, refused
}

// many answers for the entries the user may change, or with sudo for all, and names the others.
func (s *strict) many(method, list string, answer clienttest.Answer) clienttest.Answer {
	return func(raw json.RawMessage) (any, string) {
		p := decode[fields](raw)
		q, may, rooted, refused := s.sorted(method, list, p)
		s.asked = append(s.asked, q)
		if q.sudo {
			if code := s.sudo.refuse(true); code != "" {
				return nil, code
			}
		}
		p[list] = may
		out, code := answer(mustJSON(p))
		if code != "" {
			return nil, code
		}
		res := decode[fields](mustJSON(out))
		done, _ := res["entries"].([]any)
		var entries []any
		for i, path := range q.paths {
			if why := refused[i]; why != "" {
				entries = append(entries, fields{"path": path, "status": api.FileFailed, "reason": why, "no_rights": !s.old, "to": path})
				continue
			}
			status, _ := done[0].(fields)["status"].(string)
			if q.sudo && slices.Contains([]string{api.FileExists, api.FileNoTrash, api.FileNotEmpty, api.FileApart}, status) {
				s.sudo.open = true // the question belongs to the action
			}
			entries, done = append(entries, done[0]), done[1:]
		}
		res["entries"] = entries
		s.joined(q, res, rooted)
		return res, ""
	}
}

// joined has one undo take back both parts of an action.
func (s *strict) joined(q request, res fields, rooted bool) {
	id, _ := res["undo"].(string)
	if q.undo == "" {
		s.did[id] = rooted
		return
	}
	s.j.does[q.undo] = append(s.j.does[id], s.j.does[q.undo]...)
	s.did[q.undo] = s.did[q.undo] || rooted
	res["undo"] = q.undo
}

// questions is how often sudo was started.
func (s *strict) questions() int { return len(s.sent(api.MethodSudoStart)) }

func (s *strict) wantQuestions(n int) {
	s.t.Helper()
	if got := s.questions(); got != n {
		s.t.Errorf("sudo was asked for %d times, want %d", got, n)
	}
}

// wantAsked compares the requests about entries since the last call.
func (s *strict) wantAsked(want ...request) {
	s.t.Helper()
	s.settle()
	same := slices.EqualFunc(s.asked, want, func(a, b request) bool {
		return a.method == b.method && a.undo == b.undo && a.sudo == b.sudo && slices.Equal(a.paths, b.paths)
	})
	if !same {
		s.t.Errorf("asked\n%+v, want\n%+v", s.asked, want)
	}
	s.asked = nil
}

func (s *strict) has(name string, want bool) { s.t.Helper(); s.fixture.has(name, want) }
