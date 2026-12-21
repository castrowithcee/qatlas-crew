# Third-party notices

## libghostty-vt

Terminal emulation core, built from the 1.1.0 release with the source patches in `tools/buildvt/patch.go` and
linked statically.

- Source: <https://github.com/ghostty-org/ghostty>
- License: MIT, Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors

## go.mitchellh.com/libghostty

Go bindings for libghostty-vt, pinned to commit `cb560b30038f`.

- Source: <https://go.mitchellh.com/libghostty>
- License: MIT, Copyright (c) 2026 Mitchell Hashimoto

## herdr

Terminal multiplexer whose behavior qcrew follows. qcrew adapts test cases (`internal/vt/herdr_test.go`) and the
libghostty-vt source patch for cursor hyperlinks across page changes (`tools/buildvt/patch.go`) from it.

- Source: <https://github.com/herdrdev/herdr>
- License: Apache-2.0, Copyright herdr contributors
