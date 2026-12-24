package release

import "runtime"

// These values are the same in the release build, the installers and here. A test holds them together.
const (
	program       = "qcrew"
	namespace     = "qcrew-release"
	signature     = "checksums.txt.sig"
	repositoryAPI = "https://api.github.com/repos/castrowithcee/qatlas-crew"
	releaseKey    = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGtvEPA6kiU7Iirb61f66eXFfij7raFJppX/amVV6q/y"
)

// manpage is in the archives for Linux and macOS only.
const manpage = "share/man/man1/" + program + ".1"

// license is a document that every installer puts next to the program.
const license = "share/doc/" + program + "/LICENSE"

// documents lie next to the program in every archive.
var documents = []string{license, "share/doc/" + program + "/THIRD_PARTY_NOTICES.md"}

// companions are the files that come with the program for goos.
func companions(goos string) []string {
	if goos == "windows" {
		return documents
	}
	return append([]string{manpage}, documents...)
}

func archiveName(version string) string { return archiveFor(version, runtime.GOOS, runtime.GOARCH) }

func archiveFor(version, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return program + "_" + version + "_" + goos + "_" + goarch + ext
}

func programFile(goos string) string {
	if goos == "windows" {
		return program + ".exe"
	}
	return program
}
