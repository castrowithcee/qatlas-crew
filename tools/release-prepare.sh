#!/bin/sh
# Preparing step of release.json: installs Zig into the directory given as the only argument, builds
# libghostty-vt for GOOS/GOARCH there and fetches the ConPTY runtime for Windows. The Zig sums are those of
# ziglang.org/download/index.json.
set -eu
version=0.17.1
[ $# -eq 1 ] || { echo "usage: release-prepare.sh <directory>" >&2; exit 2; }
case "$(uname -s)-$(uname -m)" in
Linux-x86_64) host=x86_64-linux sum=3581863e3cbcfd0fce0efc682ce7e9e93da96668a977791d356a26d2a7e9b17a ;;
Darwin-arm64) host=aarch64-macos sum=75f1bc7a1e9852f17ec9a0c1895f767c4ec56d46bc8a834920eece1d0359dd8d ;;
*) echo "no Zig archive with a known checksum for $(uname -s) $(uname -m)" >&2; exit 1 ;;
esac
mkdir "$1/zig"
# ziglang.org can be very slow, so its community mirrors come first. The sum above decides, wherever the archive
# comes from.
got=
for base in https://pkg.hexops.org/zig https://zig.squirl.dev https://zigmirror.com "https://ziglang.org/download/$version"; do
	curl -fsSL --connect-timeout 20 --max-time 600 -o "$1/zig.tar.xz" \
		"$base/zig-$host-$version.tar.xz?source=qatlas-crew" || continue
	if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$1/zig.tar.xz"); else got=$(shasum -a 256 "$1/zig.tar.xz"); fi
	[ "${got%% *}" != "$sum" ] || break
	echo "the Zig download from $base does not match the expected SHA-256" >&2
done
[ "${got%% *}" = "$sum" ] || { echo "no source has the expected Zig archive" >&2; exit 1; }
tar -xJf "$1/zig.tar.xz" -C "$1/zig" --strip-components=1
rm "$1/zig.tar.xz"

# The step runs with the environment of the target build; the tools run on this machine.
zigdir="$1/zig"
host_run() {
	env -u GOOS -u GOARCH -u CC -u CGO_CFLAGS -u CGO_LDFLAGS CGO_ENABLED=0 PATH="$zigdir:$PATH" go run "$@"
}
host_run ./tools/buildvt -target "$GOOS/$GOARCH" -prefix "$1/vt"
if [ "$GOOS" = windows ]; then host_run ./tools/fetchconpty; fi
