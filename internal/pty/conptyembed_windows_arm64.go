package pty

import "embed"

// The files come from tools/fetchconpty. Each is named, so that a build
// without one of them fails.
//
//go:embed conptybin/arm64/conpty.dll conptybin/arm64/arm64/OpenConsole.exe
var conptyEmbedded embed.FS

const conptyEmbeddedRoot = "conptybin/arm64"
