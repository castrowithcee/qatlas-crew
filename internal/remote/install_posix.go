package remote

import (
	"path"
	"strings"
)

// The scripts are for /bin/sh on Linux and macOS, with the tools of POSIX and sha256sum or shasum.

// sumFunction prints the SHA-256 of the file $1.
const sumFunction = `sum() { if command -v sha256sum >/dev/null 2>&1; then sha256sum; else shasum -a 256; fi <"$1" | cut -d ' ' -f 1; }
`

// detectScript looks at the qcrew that a connection finds, or at the place where one would be installed.
const detectScript = sumFunction + `printf 'os=%s\narch=%s\n' "$(uname -s)" "$(uname -m)"
if command -v sha256sum >/dev/null 2>&1 || command -v shasum >/dev/null 2>&1; then echo sum=ok; fi
home=${HOME%/}
p=$(command -v qcrew 2>/dev/null) || p=
[ -n "$p" ] || p=$home/.local/bin/qcrew
if [ ! -e "$p" ] && [ ! -L "$p" ]; then
	state=none
else
	state=foreign
	case $p in
	"$home"/*/bin/qcrew)
		license=${p%/bin/qcrew}/share/doc/qcrew/LICENSE
		if [ -f "$p" ] && [ ! -L "$p" ] && [ -f "$license" ] && [ ! -L "$license" ] && [ -w "${p%/*}" ] &&
			[ -n "$(find "$p" -prune -user "$(id -u)")" ]; then state=managed; fi ;;
	esac
	if [ -x "$p" ]; then printf 'version=%s\n' "$("$p" version </dev/null 2>/dev/null | head -n 1)"; fi
	if [ -f "$p" ] && [ -r "$p" ]; then printf 'sha256=%s\n' "$(sum "$p")"; fi
fi
printf 'state=%s\npath=%s\n' "$state" "$p"
`

// receive writes its input to $new and ends, without that file, unless it has the checksum $want.
const receive = `umask 022
trap 'rm -f -- "$new"; exit 1' HUP INT TERM PIPE
fail() { rm -f -- "$new"; echo "$1" >&2; exit 1; }
mkdir -p -- "${new%/*}" || exit 1
(set -C; cat >"$new") || fail 'cannot write the file'
[ "$(sum "$new")" = "$want" ] || fail 'the checksum does not match, the transfer was incomplete or damaged'
`

// posixInstall makes the scripts for Linux and macOS.
type posixInstall installation

func (i posixInstall) file(name string) string { return path.Join(path.Dir(path.Dir(i.dest)), name) }

// staged is where the file at final waits.
func (i posixInstall) staged(final string) string { return quote(final + ".new-" + i.token) }

func (i posixInstall) receive(name, sum string) string { return i.store(i.file(name), sum, "") }

func (i posixInstall) store(final, sum, then string) string {
	return answering("new=" + i.staged(final) + "\nwant=" + sum + "\n" + sumFunction + receive + then)
}

func (i posixInstall) commit(sum string) string {
	var others strings.Builder
	for _, name := range i.files {
		final := i.file(name)
		others.WriteString("mv -f -- " + i.staged(final) + " " + quote(final) + " || fail 'cannot replace a file'\n")
	}
	if len(i.files) == 0 {
		license := i.file(licenseFile)
		others.WriteString("[ -f " + quote(license) + " ] || { mkdir -p -- " + quote(path.Dir(license)) +
			" && printf %s " + quote(ownLicense) + " >" + quote(license) + "; } || fail 'cannot write the license file'\n")
	}
	dest := quote(i.dest)
	unchanged := ""
	if i.replaces != "" {
		unchanged = `[ "$(sum ` + dest + `)" = ` + quote(i.replaces) + ` ] || fail '` + changedThere + `'
`
	}
	return i.store(i.dest, sum, `chmod 755 "$new" || fail 'cannot make the program executable'
"$new" version </dev/null >/dev/null 2>&1 || fail 'the new program does not run there'
[ ! -L `+dest+` ] && [ ! -d `+dest+` ] || fail 'the program there is no regular file'
`+unchanged+others.String()+`mv -f -- "$new" `+dest+` || fail 'cannot replace the program'
`)
}

func (i posixInstall) discard() string {
	var staged strings.Builder
	for _, name := range i.files {
		staged.WriteString(" " + i.staged(i.file(name)))
	}
	return answering("rm -f --" + staged.String())
}
