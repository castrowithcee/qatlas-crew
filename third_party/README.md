# Third-party source

`origins.json` names the version and origin of each original with its commit, tree and checksums. `just
check-third-party` downloads them and compares them with this folder. It names every changed, missing and extra file.
The check of a pull request runs it if `third_party/` or `tools/checkthirdparty/` changed, the final check always.

## libghostty-vt

The terminal core of `qcrew`, libghostty-vt, is built from the source in this folder. It is here so that anyone can read
and debug it, and so that a build does not download it.

| Folder | Content |
| --- | --- |
| `libghostty-vt/` | Source of the release, with the patches applied |
| `libghostty-vt-deps/` | Packages that its build needs, unchanged |
| `patches/libghostty-vt/` | Every change of this project to the source, one patch file each, with its purpose and origin |

`tools/buildvt` builds this source with Zig into `build/`. It builds again whenever a file in `libghostty-vt/` or
`libghostty-vt-deps/` changes. Licenses are listed in [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md).

### Change the source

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

### Update to another release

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

   Compare the sums with those the release publishes, if it does, and enter version, addresses and sums in
   `origins.json`.
2. Replace both folders with the unchanged source and commit that alone. `-f` is needed because the source brings its
   own `.gitignore` files:

   ```sh
   git rm -rq third_party/libghostty-vt third_party/libghostty-vt-deps
   rm -rf third_party/libghostty-vt third_party/libghostty-vt-deps
   cp -R "$dir/libghostty-vt-$new" third_party/libghostty-vt
   cp -R "$dir/libghostty-vt-$new-deps" third_party/libghostty-vt-deps
   git add -f third_party/libghostty-vt third_party/libghostty-vt-deps
   git add third_party/origins.json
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
   just check-third-party
   git status --short third_party   # the build leaves nothing behind
   ```

## cc-safety-net

[cc-safety-net](https://github.com/kenryu42/cc-safety-net) detects dangerous commands of coding agents. It is here so
that `qcrew` can use it instead of a checker of its own, and so that anyone can read it. `cc-safety-net/` is the
unchanged tree of the commit of a release tag, with its built `dist/`, which equals the package on npm. Its files for
agents, such as `AGENTS.md`, `CLAUDE.md` and `.claude/`, belong to that project and do not apply here. Its license is in
`cc-safety-net/LICENSE`. `cc_safety_net.go` beside it embeds that license and `dist/bin/`, all that the hook of
`cc-safety-net` loads, into `qcrew`.

### Update to another release

Start on a new branch without uncommitted changes, in the root of the repository.

1. Fetch the tag and note its commit and tree:

   ```sh
   new=2.13.0
   dir=$(mktemp -d)
   git clone -q --depth 1 --branch "v$new" https://github.com/kenryu42/cc-safety-net "$dir/source"
   git -C "$dir/source" rev-parse HEAD 'HEAD^{tree}'
   curl -fL -o "$dir/package.tgz" "https://registry.npmjs.org/cc-safety-net/-/cc-safety-net-$new.tgz"
   sha256sum "$dir/package.tgz"
   ```

2. Enter version, commit, tree, address and checksum of the package in `origins.json`.
3. Replace the folder with the tree of the commit and commit that alone. `-f` is needed because the source brings its
   own `.gitignore` files:

   ```sh
   git rm -rq third_party/cc-safety-net
   rm -rf third_party/cc-safety-net
   mkdir third_party/cc-safety-net
   git -C "$dir/source" archive HEAD | tar -x -C third_party/cc-safety-net
   git add -f third_party/cc-safety-net
   git commit -m "Import cc-safety-net $new"
   git rev-parse HEAD:third_party/cc-safety-net   # the tree from step 1
   ```

   If the tree differs, `git archive` left out or changed files through `.gitattributes`. Copy them from `$dir/source`.
4. Check license and copyright in `THIRD_PARTY_NOTICES.md`, run `just check-third-party`, then commit the rest and open
   a pull request.
