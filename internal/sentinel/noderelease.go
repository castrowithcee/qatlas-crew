package sentinel

import (
	"net/http"

	"github.com/castrowithcee/qatlas-kit/extprogram"
)

// Release is a Node.js that Crew can download.
type Release struct {
	extprogram.Program
	Client *http.Client // downloads, nil for the default one
}

// NodeRelease is the one Crew downloads: version, address, checksum and size of each archive, from SHASUMS256.txt
// of the release. tools/checknode compares it with the release. Tests replace it.
var NodeRelease = Release{Program: extprogram.Program{Name: "node", Version: nodeVersion,
	Sources: map[extprogram.Platform]extprogram.Source{
		{OS: "darwin", Arch: "arm64"}: nodeSource("darwin-arm64", ".tar.gz", "bin/node", 58495756,
			"61736b6519adcc3142aba5a7cffe0763cd750f96b58a27ea4c95f109d9fe6515"),
		{OS: "darwin", Arch: "amd64"}: nodeSource("darwin-x64", ".tar.gz", "bin/node", 60010689,
			"e03baed9ebdf74d98987bff133984d3546458ace517fe6669c6e995ff0c61a32"),
		{OS: "linux", Arch: "arm64"}: nodeSource("linux-arm64", ".tar.gz", "bin/node", 63387939,
			"445cbe20f8dd106dabd470c81bcb0f7758684dac81dc2b68dffcb8af6de927b5"),
		{OS: "linux", Arch: "amd64"}: nodeSource("linux-x64", ".tar.gz", "bin/node", 64168271,
			"1866b4e5a0116e006cdffd40c32980429760613406df18fa5e8900efd0a662cd"),
		{OS: "windows", Arch: "arm64"}: nodeSource("win-arm64", ".zip", "node.exe", 36992411,
			"41319cc1ed09ff2ec785fcc23343867d03e9479c5ebed3546a7fa50fb220729a"),
		{OS: "windows", Arch: "amd64"}: nodeSource("win-x64", ".zip", "node.exe", 41382715,
			"d2547f11d5f9b9d227c73ae32ce7c47ea9acfdf1fe77421268909c5e0c37de1e"),
	}}}

const nodeVersion = "26.15.1"

// nodeSource describes an archive of nodejs.org. Its size is also the limit of the download.
func nodeSource(target, ending, program string, size int64, sha256 string) extprogram.Source {
	name := "node-v" + nodeVersion + "-" + target
	return extprogram.Source{URL: "https://nodejs.org/dist/v" + nodeVersion + "/" + name + ending,
		SHA256: sha256, MaxBytes: size, Path: name + "/" + program}
}
