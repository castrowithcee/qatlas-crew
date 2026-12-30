set shell := ["bash", "-euc"]
set windows-shell := ["bash", "-euc"]

# The cgo bindings find libghostty-vt through pkg-config in this prefix.
export PKG_CONFIG_PATH := justfile_directory() / "build/libghostty-vt/lib/pkgconfig"
# The Windows static library is linked as a .lib file.
export CGO_LDFLAGS_ALLOW := '.*\.lib'
# Differs per worktree. A hash, because a path can contain spaces and backslashes.
worktree_id := sha256(justfile_directory())
# The Go build cache notices neither a rebuilt library nor one in another worktree, so both are part of the cgo flags.
export CGO_CPPFLAGS := "-DQCREW_WORKTREE=" + worktree_id + " -DQCREW_VT_BUILD=" + `ls -a build/libghostty-vt 2>/dev/null | grep '^\.built-' | tail -n 1 || true`

# The default of go test, 10 minutes per package, is too short for internal/ui. Stays below the limit of the CI jobs.
test_timeout := "20m"

# Build libghostty-vt from third_party and fetch the ConPTY runtime for Windows (both once), then fetch Go modules.
deps:
    go run ./tools/buildvt
    go run ./tools/fetchconpty
    go mod download

# Run qcrew from source.
run *args:
    go run ./cmd/qcrew {{args}}

# Compare third_party with the originals it names; needs the network.
check-third-party:
    go run ./tools/checkthirdparty

# Rewrite the index of the agent detection rules after changing one.
rule-index:
    go run ./tools/ruleindex

# Format, vet and tests, all packages unless some are given.
test-fast *pkgs='./...':
    test -z "$(gofmt -l .)" || { gofmt -l .; echo "gofmt: files need formatting" >&2; exit 1; }
    go vet {{pkgs}}
    go test -count=1 -timeout {{test_timeout}} {{pkgs}}

# All tests, as in the final check.
test:
    go vet ./...
    go test -count=1 -timeout {{test_timeout}} ./...

# What a pull request runs: everything compiles, and the fast tests of the packages changed since base.
test-changed base='origin/main':
    #!/usr/bin/env bash
    set -euo pipefail
    files=$(git -c core.quotePath=false diff --name-only --no-renames "$(git merge-base "{{base}}" HEAD)" HEAD)
    known=$(go list ./... | sed 's|^github.com/castrowithcee/qatlas-crew|.|')
    # These take less than a second and read the source of other packages.
    pkgs=$'./internal/archtest\n./internal/api'
    while IFS= read -r file; do
        case "$file" in
            # These change how every package is built or checked out.
            go.mod | go.sum | justfile | .gitattributes | .github/actions/* | tools/buildvt/* | tools/fetchconpty/* | third_party/*)
                pkgs=./...
                break ;;
            # The tests of other packages read these.
            .github/* | release.json | tools/release-*) pkgs+=$'\n./internal/release' ;;
            api/*) pkgs+=$'\n./internal/server\n./internal/release' ;;
            skills/*) pkgs+=$'\n./internal/cli' ;;
            # The screens of the areas show the frame drawn by internal/ui.
            internal/ui/*) pkgs+=$'\n./internal/ui\n./internal/ui/files\n./internal/ui/git\n./internal/ui/overview' ;;
        esac
        # Any other file belongs to the nearest package above it, such as test data.
        dir=$(dirname "./$file")
        while [ "$dir" != . ] && ! grep -Fxq "$dir" <<<"$known"; do dir=$(dirname "$dir"); done
        if [ "$dir" = . ]; then continue; fi
        pkgs+=$'\n'"$dir"
        # A package without tests is tested by those that import it.
        if ! compgen -G "$dir/*_test.go" >/dev/null; then
            users=$(git grep -l -F "\"github.com/castrowithcee/qatlas-crew/${dir#./}\"" -- '*.go' || true)
            while IFS= read -r user; do
                if [ -n "$user" ]; then pkgs+=$'\n'"$(dirname "./$user")"; fi
            done <<<"$users"
        fi
    done <<<"$files"
    go vet ./...
    just test-fast $(sort -u <<<"$pkgs")

# One package at a time: side by side they slow each other down, and tests that measure time fail.
# Run the test functions that are new or changed since base five times, at most 40 functions.
test-repeat base='origin/main':
    #!/usr/bin/env bash
    set -euo pipefail
    tests=$(go run github.com/castrowithcee/qatlas-kit/cmd/changedtests "$(git merge-base "{{base}}" HEAD)")
    if [ -z "$tests" ]; then echo "no new or changed tests"; exit 0; fi
    log=$(mktemp); trap 'rm -f "$log"' EXIT
    {
        failed=0
        while IFS=$'\t' read -r pkg names; do
            echo "== $pkg: $names"
            go test -v -count=5 -timeout 10m -run "^($names)\$" "$pkg" </dev/null || failed=1
        done <<<"$tests"
        exit $failed
    } 2>&1 | tee "$log" || {
        # The output of a verbose run is long: show what failed once more.
        echo "== failed"
        awk '/^=== RUN +[^\/]+$/ { text = "" }
            { text = text $0 "\n" }
            /^--- FAIL|^FAIL\t/ { failed = 1 }
            /^(---|ok|FAIL|PASS)/ { if (failed) printf "%s", text; text = ""; failed = 0 }' "$log"
        exit 1
    }

# Rewrite screen snapshots (tests read QCREW_SNAP_UPDATE).
snap-update:
    QCREW_SNAP_UPDATE=1 go test -count=1 -timeout {{test_timeout}} ./...

# Build qcrew into build/dist for all targets this system can build: Linux and Windows on Linux, macOS on macOS.
build-all:
    #!/usr/bin/env bash
    set -euo pipefail
    case "$(uname -s)" in
        Linux) targets="linux/amd64 linux/arm64 windows/amd64 windows/arm64" ;;
        Darwin) targets="darwin/amd64 darwin/arm64" ;;
        *) echo "build-all needs Linux or macOS" >&2; exit 1 ;;
    esac
    for t in $targets; do just build-target "$t"; done

# Build qcrew into build/dist for one target, such as linux/arm64.
build-target target:
    #!/usr/bin/env bash
    set -euo pipefail
    case "{{target}}" in
        linux/amd64) cc="zig cc -target x86_64-linux-gnu.2.28" ;;
        linux/arm64) cc="zig cc -target aarch64-linux-gnu.2.28" ;;
        windows/amd64) cc="zig cc -target x86_64-windows-gnu" ;;
        windows/arm64) cc="zig cc -target aarch64-windows-gnu" ;;
        darwin/amd64) cc="clang -arch x86_64 -mmacosx-version-min=13.0" ;;
        darwin/arm64) cc="clang -arch arm64 -mmacosx-version-min=13.0" ;;
        *) echo "unknown target {{target}}" >&2; exit 1 ;;
    esac
    name=$(echo "{{target}}" | tr / _)
    prefix="$PWD/build/targets/$name"
    go run ./tools/buildvt -target "{{target}}" -prefix "$prefix"
    ext=""
    case "{{target}}" in
        windows/*) ext=.exe; go run ./tools/fetchconpty ;; # the program embeds these files
    esac
    CGO_CPPFLAGS="-DQCREW_WORKTREE={{worktree_id}} -DQCREW_VT_BUILD=$(ls -a "$prefix" | grep '^\.built-')"
    export CGO_ENABLED=1 GOOS="$(dirname "{{target}}")" GOARCH="$(basename "{{target}}")" CC="$cc" CGO_CPPFLAGS \
        PKG_CONFIG_PATH="$prefix/lib/pkgconfig"
    go build -trimpath -ldflags "-s -w" -o "build/dist/qcrew_$name$ext" ./cmd/qcrew
    # Two versions for the update scenario. Their tag lets them take the release server and key of the test.
    for v in v0.0.1 v0.0.2; do
        go build -trimpath -tags qcrew_update_test \
            -ldflags "-s -w -X github.com/castrowithcee/qatlas-crew/internal/buildinfo.Version=$v" \
            -o "build/dist/update/$name/$v/qcrew$ext" ./cmd/qcrew
    done

# Install the release assets in dir on this system with a throwaway signing key and check the result.
install-check dir version:
    QCREW_RELEASE_DIR="{{dir}}" QCREW_RELEASE_VERSION="{{version}}" CGO_ENABLED=0 go test -count=1 -v ./internal/release

# Test the finished programs of a target in build/dist from the outside; they must run on this machine.
scenarios target:
    #!/usr/bin/env bash
    set -euo pipefail
    name="$(echo "{{target}}" | tr / _)"
    bin="build/dist/qcrew_$name"
    case "{{target}}" in windows/*) bin="$bin.exe" ;; *) chmod +x "$bin" ;; esac
    QCREW_BIN="$bin" QCREW_UPDATE_DIR="build/dist/update/$name" go test -count=1 -v ./internal/scenario
