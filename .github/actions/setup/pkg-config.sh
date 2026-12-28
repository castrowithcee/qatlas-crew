#!/usr/bin/env bash
# Installs pkg-config for Windows and puts it first in PATH. A failed download is repeated, a wrong checksum is not.
# pkgconf publishes no programs, so this takes the one from its Python package.
set -euo pipefail

wheel=pkgconf-3.0.7.post0-py3-none-win_amd64.whl
sum=e7906bb5ec1d0d074e397466075a8545f1c50cb11710768644f222ba8acebc7f

mkdir -p "$RUNNER_TEMP/pkg-config"
cd "$RUNNER_TEMP/pkg-config"
curl --fail --silent --show-error --location --connect-timeout 20 --max-time 120 \
    --retry 5 --retry-delay 5 --retry-all-errors --output "$wheel" \
    "https://files.pythonhosted.org/packages/e2/53/37ee781984b17e16c9b09726c438a327b242721166213411623814b89ddf/$wheel"

got=$(sha256sum <"$wheel")
got=${got%% *}
[ "$got" = "$sum" ] || { echo "::error::checksum of $wheel is $got, want $sum"; exit 1; }

# Git Bash has no unzip and its own tar reads no zip, the tar of Windows does.
"$SYSTEMROOT/System32/tar.exe" -xf "$wheel" pkgconf/.bin/pkgconf.exe
mv pkgconf/.bin/pkgconf.exe pkg-config.exe
echo "$RUNNER_TEMP/pkg-config" >>"$GITHUB_PATH"
./pkg-config.exe --version
