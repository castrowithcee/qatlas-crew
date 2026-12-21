set shell := ["bash", "-euc"]
set windows-shell := ["bash", "-euc"]

# The cgo bindings find libghostty-vt through pkg-config in this prefix.
export PKG_CONFIG_PATH := justfile_directory() / "build/libghostty-vt/lib/pkgconfig"
# The Windows static library is linked as a .lib file.
export CGO_LDFLAGS_ALLOW := '.*\.lib'
# The Go build cache does not notice a rebuilt library, so the library's build stamp is part of the cgo flags.
export CGO_CPPFLAGS := "-DQCREW_VT_BUILD=" + `ls -a build/libghostty-vt 2>/dev/null | grep '^\.built-' | tail -n 1 || true`

# Build libghostty-vt and fetch the ConPTY runtime for Windows (both once), then fetch Go modules.
deps:
    go run ./tools/buildvt
    go run ./tools/fetchconpty
    go mod download

# Run qcrew from source.
run *args:
    go run ./cmd/qcrew {{args}}

# Format, vet and tests, all packages unless some are given.
test-fast *pkgs='./...':
    test -z "$(gofmt -l .)" || { gofmt -l .; echo "gofmt: files need formatting" >&2; exit 1; }
    go vet {{pkgs}}
    go test -count=1 {{pkgs}}

# Full test run, as in CI.
test:
    go vet ./...
    go test -count=1 ./...

# Run the packages of new and changed test files five times, compared with BASE (default origin/main).
test-repeat:
    #!/usr/bin/env bash
    set -euo pipefail
    pkgs=$(git diff --name-only --diff-filter=AM "${BASE:-origin/main}...HEAD" -- '*_test.go' \
        | xargs -r -n1 dirname | sort -u | sed 's|^|./|')
    if [ -z "$pkgs" ]; then echo "no new or changed tests"; exit 0; fi
    go test -count=5 -timeout 10m $pkgs

# Rewrite screen snapshots (tests read QCREW_SNAP_UPDATE).
snap-update:
    QCREW_SNAP_UPDATE=1 go test -count=1 ./...
