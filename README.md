# Qatlas Crew

`qcrew` is a terminal tool for agentic work, built on the libghostty-vt terminal core. It runs on Linux, macOS and
Windows.

## Status

Early scaffolding. The program builds against libghostty-vt on all three systems, and `qcrew version` and
`qcrew help` work. The pseudoterminal interface is defined but not yet implemented.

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
