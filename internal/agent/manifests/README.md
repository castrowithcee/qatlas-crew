# Agent detection rules

One `<agent>.toml` per agent, named after its `id`. These files are built into `qcrew`, and running servers also fetch
them from here on `main`: a change takes effect without a release. `index.json` lists them for that.

## Taking over a change from herdr

1. Copy the file unchanged from `src/detect/manifests/` in <https://github.com/herdrdev/herdr>. `antigravity.toml` is
   `agy.toml` here, `github-copilot.toml` is `copilot.toml`.
2. Check that its `version` is higher than the one it replaces, otherwise no server takes it over. The files must stay
   below 256 KiB and must not need a newer `min_engine_version` than `internal/agent/rules.go` knows.
3. Record its SHA-256 in `../testdata/manifests.sha256`, and the herdr release in `THIRD_PARTY_NOTICES.md`.
4. Run `just rule-index`, then `just test-fast ./internal/agent`.

The files are under Apache-2.0, see `LICENSE` in this folder. Keep them byte for byte. A change of our own ends that:
state it in `THIRD_PARTY_NOTICES.md` and in the file, as the license asks.
