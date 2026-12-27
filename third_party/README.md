# Third-party source

The terminal core of `qcrew`, libghostty-vt, is built from the source in this folder. It is here so that anyone can read
and debug it, and so that a build does not download it.

| Folder | Content |
| --- | --- |
| `libghostty-vt/` | Source of the release, with the patches applied |
| `libghostty-vt-deps/` | Packages that its build needs, unchanged |
| `patches/libghostty-vt/` | Every change of this project to the source, one patch file each, with its purpose and origin |

`tools/buildvt` builds this source with Zig into `build/`. It builds again whenever a file in `libghostty-vt/` or
`libghostty-vt-deps/` changes. Licenses are listed in [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md).

## Origin

libghostty-vt 1.1.0, from <https://release.files.ghostty.org/libghostty-vt/1.1.0/>:

| Archive | Folder | SHA-256 |
| --- | --- | --- |
| `libghostty-vt-1.1.0.tar.gz` | `libghostty-vt/` | `e6bc7f1299b57c74c61fbf8d8a05cc102974d0a848731dae568bb7a362eee570` |
| `libghostty-vt-1.1.0-deps.tar.gz` | `libghostty-vt-deps/` | `a4165a3ad16193a0740eb77d1b1379d43cfd90f42d42a89bf74ce21794eb5ac8` |

## Change the source

1. Edit the files in `libghostty-vt/` and run `just deps`.
2. Write the change as a patch file into `patches/libghostty-vt/`, with paths relative to `libghostty-vt/`. While the
   change is neither staged nor committed, this prints it. Name new files with `git add -f -N <file>` before:

   ```sh
   git diff --relative=third_party/libghostty-vt -- third_party/libghostty-vt
   ```

   Put a text above the first `diff` line: what the patch does and why, where it comes from with its license, and which
   test covers it. Number the file after the existing ones.
3. Run `just test-fast ./tools/buildvt ./internal/vt`. A test there fails if a patch file and the source differ.

Never change `libghostty-vt-deps/`.

## Update to another release

Run all commands in the root of the repository, in a shell with `bash`, `curl`, `tar` and `sha256sum` (on macOS
`shasum -a 256`). Start on a new branch without uncommitted changes.

1. Choose the release and download both archives into an empty folder outside the repository. Replace `1.2.0` with the
   new version:

   ```sh
   new=1.2.0
   dir=$(mktemp -d)
   for name in libghostty-vt-$new libghostty-vt-$new-deps; do
       curl -fL -o "$dir/$name.tar.gz" "https://release.files.ghostty.org/libghostty-vt/$new/$name.tar.gz"
       tar -xzf "$dir/$name.tar.gz" -C "$dir"
   done
   sha256sum "$dir"/*.tar.gz
   ```

   Compare the sums with those the release publishes, if it does, and enter version and sums under "Origin" above.
2. Replace both folders with the unchanged source and commit that alone. `-f` is needed because the source brings its
   own `.gitignore` files:

   ```sh
   git rm -rq third_party/libghostty-vt third_party/libghostty-vt-deps
   rm -rf third_party/libghostty-vt third_party/libghostty-vt-deps
   cp -R "$dir/libghostty-vt-$new" third_party/libghostty-vt
   cp -R "$dir/libghostty-vt-$new-deps" third_party/libghostty-vt-deps
   git add -f third_party/libghostty-vt third_party/libghostty-vt-deps
   git add third_party/README.md
   git commit -m "Import libghostty-vt $new"
   ```

3. Check that Git kept every byte. This prints nothing if it did:

   ```sh
   mkdir "$dir/check"
   git archive HEAD third_party | tar -x -C "$dir/check"
   diff -r "$dir/libghostty-vt-$new" "$dir/check/third_party/libghostty-vt"
   diff -r "$dir/libghostty-vt-$new-deps" "$dir/check/third_party/libghostty-vt-deps"
   ```

4. Apply the patches in their order. The loop stages each one and stops at the first that does not apply:

   ```sh
   for patch in third_party/patches/libghostty-vt/*.patch; do
       git apply --index --directory=third_party/libghostty-vt "$patch" || { echo "does not apply: $patch"; break; }
   done
   ```

   If one does not apply, check whether the release already contains the change. If it does, delete the patch file.
   Otherwise make the change by hand and write the patch file again, as described under "Change the source". Since the
   patches before it are staged, `git diff` prints only this change. Stage it with
   `git add -f third_party/libghostty-vt`, then apply each remaining patch with the command from the loop.
5. Set `version` in `tools/buildvt/main.go`. If the release needs another Zig version, change it in
   `.github/actions/setup/action.yml`, in the cache key of `.github/workflows/build.yml`, in `tools/release-prepare.sh`
   with its checksums and in the `README.md`.
6. The Go bindings `go.mitchellh.com/libghostty` in `go.mod` have to fit the release. If the build of `./internal/vt`
   fails after the next step, update them with `go get go.mitchellh.com/libghostty@<commit>` and then `go mod tidy`.
7. Update version, packages and licenses in `THIRD_PARTY_NOTICES.md`. The packages are listed in
   `third_party/libghostty-vt/deps/libghostty-vt-third-party.json`.
8. Build and test, then commit the rest and open a pull request:

   ```sh
   just deps
   just test-fast
   git status --short third_party   # the build leaves nothing behind
   ```
