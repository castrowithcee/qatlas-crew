// How the command of an agent is written for the shells of Windows follows
// herdr (src/platform/windows.rs), Copyright herdr contributors, licensed under
// the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"encoding/base64"
	"encoding/binary"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// plainEverywhere matches what means itself in every shell.
var plainEverywhere = regexp.MustCompile(`^(-[A-Za-z0-9_-]*|[A-Za-z0-9_./][A-Za-z0-9_./:-]*)$`)

// shellCommand writes a command as it is typed into a shell with this program
// name. The first word must be plain.
func shellCommand(argv []string, shell, goos string) (string, error) {
	plain := true
	for _, a := range argv {
		if !utf8.ValidString(a) || strings.ContainsFunc(a, unicode.IsControl) {
			return "", invalid("an argument has control characters")
		}
		plain = plain && plainEverywhere.MatchString(a)
	}
	rule, known := shellQuoting[strings.ToLower(shell)]
	switch {
	case plain:
		return strings.Join(argv, " "), nil
	case goos == "windows" && rule == quotePowerShell:
		return powershellScript(argv)
	case goos == "windows":
		script, err := powershellScript(argv)
		return "powershell.exe -NoLogo -NoProfile -EncodedCommand " + encodedScript(script), err
	case !known:
		return "", invalid("the shell of the pane takes only arguments that need no quotes")
	}
	return quoteWords(argv, rule)
}

func quoteWords(argv []string, rule int) (string, error) {
	words := slices.Clone(argv)
	for i, a := range words {
		if plainEverywhere.MatchString(a) {
			continue
		}
		quoted, err := quotePath(a, rule)
		if err != nil {
			return "", err
		}
		words[i] = quoted
	}
	return strings.Join(words, " "), nil
}

// powershellScript starts a script with its arguments, and any other program
// through a command line of its own: Windows PowerShell loses the quotes in
// arguments that it passes on.
func powershellScript(argv []string) (string, error) {
	line := make([]string, len(argv)-1)
	for i, a := range argv[1:] {
		line[i] = commandLineArg(a)
	}
	program, args := argv[0], argv[1:]
	call, err := quoteWords(args, quotePowerShell)
	if err != nil {
		return "", err
	}
	list, err := quotePath(strings.Join(line, " "), quotePowerShell)
	return "if((Get-Command " + program + " -ErrorAction SilentlyContinue).CommandType -eq 'ExternalScript'){& " +
		program + " " + call + "}else{Start-Process -FilePath " + program + " -ArgumentList " + list +
		" -NoNewWindow -Wait}", err
}

func encodedScript(script string) string {
	var b []byte
	for _, u := range utf16.Encode([]rune(script)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// commandLineArg quotes an argument the way programs on Windows read it.
func commandLineArg(a string) string {
	if a != "" && !strings.ContainsAny(a, " \t\n\v\"") {
		return a
	}
	var b strings.Builder
	b.WriteByte('"')
	backslashes := 0
	for _, r := range a {
		switch r {
		case '\\':
			backslashes++
			continue
		case '"':
			b.WriteString(strings.Repeat(`\`, 2*backslashes+1))
		default:
			b.WriteString(strings.Repeat(`\`, backslashes))
		}
		backslashes = 0
		b.WriteRune(r)
	}
	b.WriteString(strings.Repeat(`\`, 2*backslashes) + `"`)
	return b.String()
}
