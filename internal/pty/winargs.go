package pty

import (
	"errors"
	"strings"
	"unicode/utf16"
)

// The Windows command line and environment block are built here without
// build tags so that every platform tests them. The cases follow herdr's
// patches to portable-pty (Apache-2.0, see THIRD_PARTY_NOTICES.md).

// windowsCommandLine joins argv into a Windows command line, quoted for
// CommandLineToArgvW. cmd.exe is the exception: it parses the text after /c
// or /k as shell text, so the arguments after that switch are appended as
// written, separated by spaces. Quoting them would change what cmd runs.
func windowsCommandLine(argv []string) (string, error) {
	var b strings.Builder
	raw := false
	for i, a := range argv {
		if strings.IndexByte(a, 0) >= 0 {
			return "", errors.New("pty: argument contains NUL")
		}
		if i > 0 {
			b.WriteByte(' ')
		}
		switch {
		case i == 0 && strings.ContainsAny(a, " \t"):
			b.WriteString(`"` + a + `"`) // argv[0] knows no backslash escapes
		case i == 0 || raw:
			b.WriteString(a)
		default:
			b.WriteString(escapeArg(a))
		}
		raw = raw || (isCmd(argv[0]) && (strings.EqualFold(a, "/c") || strings.EqualFold(a, "/k")))
	}
	return b.String(), nil
}

func isCmd(program string) bool { return strings.EqualFold(windowsName(program), "cmd") }

// escapeArg quotes one argument: backslashes count only before a quote.
func escapeArg(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\n\v\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			slashes++
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes+1))
			slashes = 0
		default:
			slashes = 0
		}
		b.WriteByte(s[i])
	}
	b.WriteString(strings.Repeat(`\`, slashes))
	b.WriteByte('"')
	return b.String()
}

// envBlock encodes env as a CreateProcessW environment block. Entries that
// cannot form one name=value record (no '=', or a NUL inside) are dropped:
// one of them makes CreateProcessW fail for the whole block.
func envBlock(env []string) []uint16 {
	var block []uint16
	for _, kv := range env {
		if len(envKey(kv)) == len(kv) || strings.IndexByte(kv, 0) >= 0 {
			continue
		}
		block = append(block, utf16.Encode([]rune(kv))...)
		block = append(block, 0)
	}
	if len(block) == 0 {
		block = append(block, 0)
	}
	return append(block, 0)
}
