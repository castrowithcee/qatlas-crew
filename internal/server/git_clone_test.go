package server

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// cloneSource serves the repository tool.git over TLS on this machine, through wrap if given, and returns its address.
func cloneSource(t *testing.T, wrap func(http.Handler) http.Handler) string {
	t.Helper()
	program, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git")
	}
	home, root := t.TempDir(), t.TempDir()
	config := filepath.Join(home, "gitconfig")
	put(t, config, "[http]\n\tsslVerify = false\n[user]\n\tname = t\n\temail = t@example.invalid\n")
	for name, value := range map[string]string{"HOME": home, "USERPROFILE": home, "GIT_CONFIG_GLOBAL": config,
		"GIT_CONFIG_NOSYSTEM": "1", "XDG_CONFIG_HOME": filepath.Join(home, "xdg")} {
		t.Setenv(name, value)
	}
	work := filepath.Join(root, "work")
	gitAt(t, work, "init", "-q", "-b", "main")
	put(t, filepath.Join(work, "a.txt"), "a\n")
	commitAll(t, work, "first")
	gitAt(t, root, "clone", "-q", "--bare", work, filepath.Join(root, "tool.git"))
	var handler http.Handler = &cgi.Handler{Path: program, Args: []string{"http-backend"},
		Env:        []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"},
		InheritEnv: []string{"HOME", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM", "SystemRoot"}}
	if wrap != nil {
		handler = wrap(handler)
	}
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	return server.URL + "/tool.git"
}

// holdBack holds back the objects until release is closed, and tells asked about it.
func holdBack(asked chan<- struct{}, release <-chan struct{}) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
			if bytes.Contains(body, []byte("want ")) {
				select {
				case asked <- struct{}{}:
				default:
				}
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func holdsNothing(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Errorf("%s holds %v, %v", dir, entries, err)
	}
}

func spaceNames(c *testClient) (out []string) {
	for _, sp := range c.state().Spaces {
		out = append(out, sp.Name)
	}
	return out
}

func TestCloneOpensTheRepositoryAsASpace(t *testing.T) {
	address := cloneSource(t, nil)
	s := startServer(t, newFake())
	c, _ := s.attach(80, 24)
	dir := t.TempDir()
	_, last := runSync(c, api.MethodGitClone, api.GitClone{Address: address, Dir: dir, Name: "tool"})
	if last.Failed || last.Space == "" {
		t.Fatalf("%+v", last)
	}
	if _, err := os.Stat(filepath.Join(dir, "tool", "a.txt")); err != nil {
		t.Fatal(err)
	}
	if got := spaceNames(c); !slices.Contains(got, "tool") {
		t.Errorf("spaces %q", got)
	}
}

func TestCloneGoesOnWithoutItsClient(t *testing.T) {
	asked, release := make(chan struct{}, 1), make(chan struct{})
	address := cloneSource(t, holdBack(asked, release))
	s := startServer(t, newFake())
	first, _ := s.attach(80, 24)
	dir := t.TempDir()
	first.must(api.MethodGitClone, api.GitClone{Address: address, Dir: dir, Name: "tool"}, nil)
	<-asked
	_ = first.conn.Close()
	second, _ := s.attach(80, 24)
	close(release)
	testutil.WaitFor(t, deadline, "the space", func() bool { return slices.Contains(spaceNames(second), "tool") })
}

func TestCloneCancelledLeavesNothing(t *testing.T) {
	asked := make(chan struct{}, 1)
	address := cloneSource(t, holdBack(asked, nil))
	s := startServer(t, newFake())
	c, _ := s.attach(80, 24)
	dir := t.TempDir()
	var started api.GitStarted
	c.must(api.MethodGitClone, api.GitClone{Address: address, Dir: dir, Name: "tool"}, &started)
	<-asked
	c.must(api.MethodGitJobCancel, api.GitJobRef{Job: started.Job}, nil)
	_, last := followJob(c, started.Job)
	if !last.Failed || last.Login || last.Leftover != "" || last.Hint != "Cancelled." {
		t.Fatalf("%+v", last)
	}
	holdsNothing(t, dir)
}

func TestCloneWithoutLogin(t *testing.T) {
	address := cloneSource(t, func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
			w.WriteHeader(http.StatusUnauthorized)
		})
	})
	s := startServer(t, newFake())
	c, _ := s.attach(80, 24)
	dir := t.TempDir()
	lines, last := runSync(c, api.MethodGitClone, api.GitClone{Address: address, Dir: dir, Name: "tool"})
	if !last.Failed || !last.Login || len(lines) == 0 {
		t.Fatalf("%q %+v", lines, last)
	}
	holdsNothing(t, dir)
}

func TestCloneRefuses(t *testing.T) {
	s := startServer(t, newFake())
	c, _ := s.attach(80, 24)
	dir := t.TempDir()
	put(t, filepath.Join(dir, "taken", "mine"), "1")
	const fine = "https://example.com/tool"
	for _, p := range []api.GitClone{
		{Address: "http://example.com/tool", Dir: dir, Name: "x"},
		{Address: "git://example.com/tool", Dir: dir, Name: "x"},
		{Address: dir, Dir: dir, Name: "x"},
		{Address: "ext::sh -c id", Dir: dir, Name: "x"},
		{Address: "https://me:made-up@example.com/tool", Dir: dir, Name: "x"},
		{Address: "ssh://me:made-up@example.com/tool", Dir: dir, Name: "x"},
		{Address: fine, Dir: dir, Name: ""},
		{Address: fine, Dir: dir, Name: ".."},
		{Address: fine, Dir: dir, Name: "a/b"},
		{Address: fine, Dir: dir, Name: `a\b`},
		{Address: fine, Dir: dir, Name: "-x"},
		{Address: fine, Dir: dir, Name: "taken"},
		{Address: fine, Dir: "relative", Name: "x"},
		{Address: fine, Dir: filepath.Join(dir, "missing"), Name: "x"},
	} {
		var refused *proto.Error
		if err := c.call(api.MethodGitClone, p, nil); !errors.As(err, &refused) || refused.Code != api.CodeInvalid ||
			strings.Contains(refused.Message, "made-up") {
			t.Errorf("%+v gives %v", p, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the missing folder was made")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("%s holds %v", dir, entries)
	}
}

func TestMaskedTakesOutWhoLogsIn(t *testing.T) {
	const said = "fatal: unable to access 'https://me:made-up@example.com/tool'"
	if got := userInfo.ReplaceAllString(said, "://"); got != "fatal: unable to access 'https://example.com/tool'" {
		t.Errorf("%q", got)
	}
}

// A client that connects later learns what runs, and every one that follows it learns how it ended.
func TestCloneListIsForEveryClient(t *testing.T) {
	asked, release := make(chan struct{}, 1), make(chan struct{})
	address := cloneSource(t, holdBack(asked, release))
	s := startServer(t, newFake())
	first, _ := s.attach(80, 24)
	dir := t.TempDir()
	first.must(api.MethodGitClone, api.GitClone{Address: address, Dir: dir, Name: "tool"}, nil)
	<-asked
	_ = first.conn.Close()
	second, _ := s.attach(80, 24)
	third, _ := s.attach(80, 24)
	var list api.GitClones
	second.must(api.MethodGitClones, nil, &list)
	if len(list.Clones) != 1 || list.Clones[0].Address != address || list.Clones[0].Dir != dir || list.Clones[0].Name != "tool" {
		t.Fatalf("%+v", list)
	}
	close(release)
	for _, c := range []*testClient{second, third} {
		if _, last := followJob(c, list.Clones[0].Job); last.Failed || last.Space == "" {
			t.Errorf("%+v", last)
		}
	}
	list = api.GitClones{}
	second.must(api.MethodGitClones, nil, &list)
	if len(list.Clones) != 0 {
		t.Errorf("ended clone listed: %+v", list)
	}
}

func TestCloneListedIsCancelledByAnotherClient(t *testing.T) {
	asked := make(chan struct{}, 1)
	address := cloneSource(t, holdBack(asked, nil))
	s := startServer(t, newFake())
	first, _ := s.attach(80, 24)
	dir := t.TempDir()
	first.must(api.MethodGitClone, api.GitClone{Address: address, Dir: dir, Name: "tool"}, nil)
	<-asked
	_ = first.conn.Close()
	second, _ := s.attach(80, 24)
	var list api.GitClones
	second.must(api.MethodGitClones, nil, &list)
	if len(list.Clones) != 1 {
		t.Fatalf("%+v", list)
	}
	second.must(api.MethodGitJobCancel, api.GitJobRef{Job: list.Clones[0].Job}, nil)
	if _, last := followJob(second, list.Clones[0].Job); last.Hint != "Cancelled." {
		t.Errorf("%+v", last)
	}
	holdsNothing(t, dir)
}
