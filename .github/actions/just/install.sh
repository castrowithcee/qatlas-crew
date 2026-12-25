#!/usr/bin/env bash
# Installs just for the runner and adds it to PATH. A failed download is repeated, a wrong checksum is not.
set -euo pipefail

version=1.60.0
# From SHA256SUMS of the release.
case "$RUNNER_OS-$RUNNER_ARCH" in
    Linux-X64) asset=x86_64-unknown-linux-musl.tar.gz sum=c8f0c3c43a4ad4061857a491dce23427f2828f24cff2ebb6dd8d8024ba79a131 ;;
    Linux-ARM64) asset=aarch64-unknown-linux-musl.tar.gz sum=0f87f3faa0b6de4316e75e599543d9011476299702015191ad085870466125ca ;;
    macOS-X64) asset=x86_64-apple-darwin.tar.gz sum=b6eb1eac785f2cde6257b5414848e45402151b491ca1fa18db622c7c8554eb77 ;;
    macOS-ARM64) asset=aarch64-apple-darwin.tar.gz sum=e106705404a9d8a6309378437503bc32d5e81c60afb194996ea8079f0936debd ;;
    Windows-X64) asset=x86_64-pc-windows-msvc.zip sum=a23fd42ff359286f4e5144c95d577c5dcda5f8ad4087c0c57ed03178c71adec0 ;;
    Windows-ARM64) asset=aarch64-pc-windows-msvc.zip sum=8f7fa830382e21a57e8ab72f62cbb2b624d84e990740c553560b3b0562347027 ;;
    *) echo "::error::no just for $RUNNER_OS $RUNNER_ARCH"; exit 1 ;;
esac

mkdir -p "$RUNNER_TEMP/just"
cd "$RUNNER_TEMP/just"
curl --fail --silent --show-error --location --connect-timeout 20 --max-time 120 \
    --retry 5 --retry-delay 5 --retry-all-errors --output "$asset" \
    "${JUST_RELEASES:-https://github.com/casey/just/releases/download}/$version/just-$version-$asset"

if command -v sha256sum >/dev/null; then got=$(sha256sum <"$asset"); else got=$(shasum -a 256 <"$asset"); fi
got=${got%% *}
[ "$got" = "$sum" ] || { echo "::error::checksum of just-$version-$asset is $got, want $sum"; exit 1; }

case "$asset" in
    # Git Bash has no unzip and its own tar reads no zip, the tar of Windows does.
    *.zip) "$SYSTEMROOT/System32/tar.exe" -xf "$asset" just.exe ;;
    *) tar -xzf "$asset" just ;;
esac
echo "$RUNNER_TEMP/just" >>"$GITHUB_PATH"
./just --version
