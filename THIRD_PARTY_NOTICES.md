# Third-party notices

## libghostty-vt

Terminal emulation core, built from the 1.1.0 release and linked statically.

- Source: <https://github.com/ghostty-org/ghostty>
- License: MIT, Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors

## go.mitchellh.com/libghostty

Go bindings for libghostty-vt, pinned to commit `cb560b30038f`.

- Source: <https://go.mitchellh.com/libghostty>
- License: MIT, Copyright (c) 2026 Mitchell Hashimoto

## go.yaml.in/yaml/v3

YAML parser for the settings file, version 3.0.6.

- Source: <https://github.com/yaml/go-yaml>
- License: MIT and Apache-2.0, Copyright (c) 2006-2011 Kirill Simonov, Copyright (c) 2011-2019 Canonical Ltd

## golang.org/x/sys

System calls, version 0.51.0.

- Source: <https://go.googlesource.com/sys>
- License: BSD-3-Clause, Copyright 2009 The Go Authors

## herdr agent detection rules

The 22 rule files in `internal/agent/manifests/` are copied unchanged from herdr 0.9.5. They decide the status of an
agent from what its terminal shows. The Rust-specific parts of their regular expressions are translated to Go in
`internal/agent/pattern.go`, the files themselves are not edited.

- Source: <https://github.com/herdrdev/herdr>, `src/detect/manifests/`
- License: Apache-2.0, copy in `internal/agent/manifests/LICENSE`

## github.com/pelletier/go-toml/v2

TOML reader for the detection rule files, version v2.4.3.

- Source: <https://github.com/pelletier/go-toml>
- License: MIT, Copyright (c) 2021 - 2023 Thomas Pelletier
