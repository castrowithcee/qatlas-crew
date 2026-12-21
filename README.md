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
Further recipes: `test` (full run as in CI), `test-repeat` (run new and changed tests five times) and
`snap-update` (rewrite screen snapshots).

## License

AGPL-3.0, see `LICENSE`. Third-party components are listed in `THIRD_PARTY_NOTICES.md`.
