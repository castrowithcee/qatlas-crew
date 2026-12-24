// Package testrelease is a local stand-in for the releases of qcrew on GitHub, with a signing key made for the test.
// It names the files of a release itself, so that it also checks the names the program looks for.
package testrelease

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	"golang.org/x/crypto/ssh"
)

const (
	repository = "/repos/castrowithcee/qatlas-crew"
	namespace  = "qcrew-release"
	// Checksums and Signature are assets of every release.
	Checksums = "checksums.txt"
	Signature = "checksums.txt.sig"
)

// Archive is the asset with the program for this system.
func Archive(version string) string { return archive(runtime.GOOS, version) }

func archive(goos, version string) string {
	return releasebuild.ArchiveName("qcrew", version, goos, runtime.GOARCH)
}

// Files returns the files next to the program as version brings them, by their path below the prefix.
func Files(version string) map[string][]byte { return files(runtime.GOOS, version) }

func files(goos, version string) map[string][]byte {
	files := map[string][]byte{}
	for _, name := range []string{"share/doc/qcrew/LICENSE", "share/doc/qcrew/THIRD_PARTY_NOTICES.md"} {
		files[name] = []byte(name + " of " + version)
	}
	if goos != "windows" {
		files["share/man/man1/qcrew.1"] = []byte("manpage of " + version)
	}
	return files
}

// Program is the path of the program below the prefix.
func Program() string { return program(runtime.GOOS) }

func program(goos string) string {
	if goos == "windows" {
		return "bin/qcrew.exe"
	}
	return "bin/qcrew"
}

// Server answers like the API of the repository.
type Server struct {
	t      testing.TB
	url    string
	signer ssh.Signer

	mu       sync.Mutex
	releases []release
	assets   [][]byte // by id
	onAsset  func(w http.ResponseWriter, name string) bool
}

type release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []asset `json:"assets"`
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// New starts a server without releases on a free port until the end of the test.
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{t: t, signer: releasetest.NewSigner(t)}
	h := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(h.Close)
	s.url = h.URL
	return s
}

// API is the address of the repository.
func (s *Server) API() string { return s.url + repository }

// Key is the public key that signs the releases, as a line of an authorized_keys file.
func (s *Server) Key() string { return authorized(s.signer) }

// OtherKey is a key that signs nothing.
func (s *Server) OtherKey() string { return authorized(releasetest.NewSigner(s.t)) }

func authorized(signer ssh.Signer) string {
	key := signer.PublicKey()
	return key.Type() + " " + base64.StdEncoding.EncodeToString(key.Marshal())
}

// Publish makes program the only release besides those of other versions. spoil can change the assets after they
// are signed. One that is nil is listed, but cannot be loaded.
func (s *Server) Publish(version string, program []byte, spoil ...func(assets map[string][]byte)) {
	s.t.Helper()
	s.PublishFor(runtime.GOOS, version, program, spoil...)
}

// PublishFor is Publish with an archive for goos instead of this system.
func (s *Server) PublishFor(goos, version string, body []byte, spoil ...func(assets map[string][]byte)) {
	s.t.Helper()
	entries := []releasetest.File{{Name: program(goos), Body: body}}
	for name, body := range files(goos, version) {
		entries = append(entries, releasetest.File{Name: name, Body: body})
	}
	name := archive(goos, version)
	assets := releasetest.Release(s.t, s.signer, namespace, Signature,
		map[string][]byte{name: releasetest.Archive(s.t, name, entries...)})
	for _, fn := range spoil {
		fn(assets)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r := release{Tag: version, Prerelease: strings.Contains(version, "-")}
	for _, name := range slices.Sorted(maps.Keys(assets)) {
		r.Assets = append(r.Assets, asset{name, fmt.Sprintf("%s/releases/assets/%d", s.API(), len(s.assets))})
		s.assets = append(s.assets, assets[name])
	}
	s.releases = slices.DeleteFunc(s.releases, func(r release) bool { return r.Tag == version })
	s.releases = append(s.releases, r)
}

// OnAsset has fn answer the requests for assets. Where it returns false, the server answers.
func (s *Server) OnAsset(fn func(w http.ResponseWriter, name string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onAsset = fn
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, repository+"/releases")
	if asset, ok := strings.CutPrefix(path, "/assets/"); ok {
		s.serveAsset(w, asset)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tag, tagged := strings.CutPrefix(path, "/tags/")
	at := slices.IndexFunc(s.releases, func(r release) bool { return r.Tag == tag })
	switch {
	case path == "" && r.URL.Query().Get("page") == "1":
		_ = json.NewEncoder(w).Encode(append([]release{}, s.releases...))
	case path == "":
		_, _ = w.Write([]byte("[]"))
	case tagged && at >= 0:
		_ = json.NewEncoder(w).Encode(s.releases[at])
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) serveAsset(w http.ResponseWriter, id string) {
	s.mu.Lock()
	var name string
	var body []byte
	for _, r := range s.releases {
		for _, a := range r.Assets {
			if n := strings.TrimPrefix(a.URL, s.API()+"/releases/assets/"); n == id {
				var at int
				_, _ = fmt.Sscan(id, &at)
				name, body = a.Name, s.assets[at]
			}
		}
	}
	hook := s.onAsset
	s.mu.Unlock()
	if name != "" && hook != nil && hook(w, name) {
		return
	}
	if body == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}
