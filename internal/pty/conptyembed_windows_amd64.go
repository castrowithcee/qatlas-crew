package pty

import "embed"

// The files come from tools/fetchconpty. Each is named, so that a build
// without one of them fails.
//
//go:embed conptybin/amd64/conpty.dll conptybin/amd64/x64/OpenConsole.exe conptybin/amd64/arm64/OpenConsole.exe
var conptyEmbedded embed.FS

const conptyEmbeddedRoot = "conptybin/amd64"
