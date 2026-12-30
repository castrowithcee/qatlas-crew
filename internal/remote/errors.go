package remote

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Why a target cannot be used. An *Error wraps one of them.
var (
	ErrAuthRequired   = errors.New("ssh needs you to log in")
	ErrHostKeyUnknown = errors.New("the host key is not known yet")
	ErrHostKeyChanged = errors.New("the host key has changed")
	ErrUnreachable    = errors.New("the target cannot be reached")
	ErrNotInstalled   = errors.New("qcrew is not installed there, or too old")
	ErrOtherVersion   = errors.New("qcrew there speaks another protocol version")
	ErrNotRunning     = errors.New("the session does not run there")
	ErrLost           = errors.New("the connection broke off")
	ErrFailed         = errors.New("the command on the target failed")
)

const (
	// maxDetail is how much of what ssh and the target say is shown.
	maxDetail = 4 << 10
	// exitSSH is the status of ssh for its own failures.
	exitSSH = 255
	// exitNotFound is the status of a shell for a missing program.
	exitNotFound = 127
)

// Error is why a target could not be used. Its message is fit for a terminal.
type Error struct {
	Target string
	Config string // the ssh configuration file of its own, "" for none
	// Program is the chosen ssh, "" for the one in PATH.
	Program string
	Kind    error  // one of the errors above
	Status  int    // of ssh, -1 if it was ended
	Detail  string // what ssh and the target wrote, without control characters

	mute bool // the command ended before it, or a script that runs it, said anything
}

func (e *Error) Unwrap() error { return e.Kind }

func (e *Error) Error() string {
	msg := fmt.Sprintf("%s: %v", e.Target, e.Kind)
	if e.Kind == ErrFailed {
		msg += fmt.Sprintf(" (status %d)", e.Status)
	}
	check := Command(e.Program, e.Config, e.Target)
	switch e.Kind {
	case ErrHostKeyUnknown:
		msg += fmt.Sprintf(". Check it yourself with '%s' and accept it only if the fingerprint is right", check)
	case ErrHostKeyChanged:
		msg += fmt.Sprintf(". This can be an attack. Check it yourself with '%s', which names the old entry", check)
	}
	if e.Detail != "" {
		msg += "\n" + e.Detail
	}
	return msg
}

// Word returns s as one word of a command line that people can copy.
func Word(s string) string {
	if s != "" && strings.Trim(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789@._-:/[]") == "" {
		return s
	}
	return quote(s)
}

// classify reads the end of ssh. ready says whether the target had answered.
func classify(status int, stderr string, ready bool) error {
	low := strings.ToLower(stderr)
	if ready {
		if status == exitSSH || status < 0 {
			return ErrLost
		}
		return ErrFailed
	}
	switch {
	case strings.Contains(low, "remote host identification has changed"):
		return ErrHostKeyChanged
	case strings.Contains(low, "host key verification failed"):
		return ErrHostKeyUnknown
	case needsLogin(low):
		return ErrAuthRequired
	case status == exitNotFound || strings.Contains(low, `unknown command "`+BridgeCommand+`"`):
		return ErrNotInstalled
	case status == ExitNotRunning:
		return ErrNotRunning
	case status == exitSSH || status < 0:
		return ErrUnreachable
	}
	return ErrFailed
}

// proxyHidesWhy says that a connection through ProxyJump or ProxyCommand ended with no other reason than that. With
// ControlPersist, ssh discards what the proxy writes, such as a refused login or an unknown host key.
func proxyHidesWhy(err error) bool {
	var e *Error
	if !errors.As(err, &e) || e.Kind != ErrUnreachable || e.Status != exitSSH {
		return false
	}
	low := strings.ToLower(e.Detail)
	// ssh has no address for the other end of a proxy.
	return strings.Contains(low, "connection closed by unknown port 65535") ||
		strings.Contains(low, "connection reset by unknown port 65535")
}

// needsLogin is narrow, as in herdr: a refused file is not a refused login.
func needsLogin(low string) bool {
	if strings.Contains(low, "too many authentication failures") {
		return true
	}
	if strings.Contains(low, "signing failed") {
		return strings.Contains(low, "sign_and_send_pubkey") || strings.Contains(low, "agent")
	}
	if !strings.Contains(low, "permission denied") {
		return false
	}
	for _, method := range []string{"(publickey", "(keyboard-interactive", "(password", "(gssapi"} {
		if strings.Contains(low, method) {
			return true
		}
	}
	return false
}

// Clean drops what could steer a terminal from text of another machine.
func Clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "?"))
	if len(s) > maxDetail {
		s = strings.ToValidUTF8(s[:maxDetail], "")
	}
	return strings.TrimSpace(s)
}
