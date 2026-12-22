# Qatlas Crew

`qcrew` is a terminal tool for agentic work, built on the libghostty-vt terminal core. It runs on Linux, macOS and
Windows.

## Status

Early development, without a published release yet. `qcrew help` lists what works.

## Installation

These commands work from the first published release on. They install into your user folder, without
administrator rights.

Linux and macOS:

```sh
curl -fsSL https://github.com/castrowithcee/qatlas-crew/releases/latest/download/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://github.com/castrowithcee/qatlas-crew/releases/latest/download/install.ps1 | iex
```

These install the newest stable release. A pre-release is installed by naming its version, here with the
invented `v1.0.0-rc.1`:

```sh
curl -fsSL https://github.com/castrowithcee/qatlas-crew/releases/download/v1.0.0-rc.1/install.sh | sh -s -- v1.0.0-rc.1
```

```powershell
$env:QCREW_VERSION = "v1.0.0-rc.1"; irm https://github.com/castrowithcee/qatlas-crew/releases/download/v1.0.0-rc.1/install.ps1 | iex
```

The program lands in `~/.local/bin/qcrew` on Linux and macOS and in `%LOCALAPPDATA%\Programs\qcrew\bin` on Windows;
the installer adds that folder to your `PATH` if needed. Before it installs anything, it checks the signature of
`checksums.txt` against the release key built into it and the SHA-256 of the archive. This needs `ssh-keygen`,
part of OpenSSH.

## Build

Requirements: Go 1.26.8, Zig 0.17.1, [just](https://github.com/casey/just), a C compiler for cgo and
`pkg-config`. On Windows, run `just` from a shell with `bash`, such as Git Bash.

```sh
just deps        # download, verify and build libghostty-vt 1.1.0, fetch Go modules
just run version
just test-fast   # format, vet and tests
```

`just deps` downloads the libghostty-vt release, checks its SHA-256 checksum and builds it with Zig into `build/`.
Further recipes: `test` (full run as in CI), `test-repeat` (run new and changed tests five times),
`snap-update` (rewrite screen snapshots), `build-all` (programs for Linux and Windows on Linux, for macOS on macOS,
into `build/dist`) and `scenarios` (test such a program from the outside).

## Settings and data

Everything lives under `~/.qatlas/crew/` (override with `QCREW_HOME`): `config.yaml` for settings, and the folders
`state/`, `cache/`, `run/`, `logs/` and `plugins/`. `qcrew` creates the folders itself, readable only by you (`0700`,
files `0600`) on Linux and macOS.

`config.yaml` is YAML and must start with a format number. A missing setting uses its default. A wrong setting or a
file with an unknown format number does not stop `qcrew`: the default applies and the error is shown with its line
and the next step. The file is re-read while `qcrew` runs.

```yaml
format: 1
scrollback_lines: 10000   # 100 to 1000000
```

Saved state files carry a format number too. A file with an unknown number is reported and never overwritten.

## License

AGPL-3.0, see `LICENSE`. Third-party components are listed in `THIRD_PARTY_NOTICES.md`.
