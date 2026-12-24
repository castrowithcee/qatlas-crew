package remote

import (
	"bytes"
	"context"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"time"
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

// ownLicense marks an installation of a program that came without the files of a release.
const ownLicense = "qcrew is licensed under Apache-2.0: https://github.com/castrowithcee/qatlas-crew\n"

// Install transfers program and the files next to it, by their path below the prefix, and replaces
// qcrew at in.Path in one step. It leaves the previous version unchanged if anything fails.
func (s SSH) Install(ctx context.Context, in Install, program []byte, companions map[string][]byte) (err error) {
	token, err := newID()
	if err != nil {
		return err
	}
	prefix := path.Dir(path.Dir(in.Path))
	var staged, moves []string
	defer func() {
		if err != nil && len(staged) > 0 { // ctx may have ended
			clear, cancel := context.WithTimeout(context.Background(), queryTimeout)
			defer cancel()
			_ = s.Run(clear, "rm -f -- "+strings.Join(staged, " "), nil, io.Discard)
		}
	}()
	for _, name := range slices.Sorted(maps.Keys(companions)) {
		final := path.Join(prefix, name)
		tmp := quote(final + ".new-" + token)
		staged = append(staged, tmp)
		if err := s.send(ctx, "new="+tmp+"\n", companions[name], ""); err != nil {
			return err
		}
		moves = append(moves, "mv -f -- "+tmp+" "+quote(final)+" || fail 'cannot replace a file'\n")
	}
	if len(companions) == 0 {
		license := quote(path.Join(prefix, "share/doc/qcrew/LICENSE"))
		moves = append(moves, "[ -f "+license+" ] || { mkdir -p -- "+quote(path.Join(prefix, "share/doc/qcrew"))+
			" && printf %s "+quote(ownLicense)+" >"+license+"; } || fail 'cannot write the license file'\n")
	}
	dest := quote(in.Path)
	commit := `chmod 755 "$new" || fail 'cannot make the program executable'
"$new" version </dev/null >/dev/null 2>&1 || fail 'the new program does not run there'
[ ! -L ` + dest + ` ] && [ ! -d ` + dest + ` ] || fail 'the program there is no regular file'
` + strings.Join(moves, "") + `mv -f -- "$new" ` + dest + ` || fail 'cannot replace the program'
`
	return s.send(ctx, "new="+quote(in.Path+".new-"+token)+"\n", program, commit)
}

// send runs receive with body as its input and then the script then.
func (s SSH) send(ctx context.Context, set string, body []byte, then string) error {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	script := set + "want=" + Sum(body) + "\n" + sumFunction + receive + then
	return s.Run(ctx, script, bytes.NewReader(body), &head{})
}

// transferTimeout bounds one file, also over a slow line.
const transferTimeout = 15 * time.Minute
