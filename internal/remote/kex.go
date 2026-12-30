package remote

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// kexTimeout is how long the question for the key exchange may take.
const kexTimeout = 8 * time.Second

// Only these names are taken from what ssh writes, much of which the other machine chooses.
var (
	postQuantum = []string{"mlkem768x25519-sha256", "sntrup761x25519-sha512", "sntrup761x25519-sha512@openssh.com"}
	classical   = []string{"curve25519-sha256", "curve25519-sha256@libssh.org", "ecdh-sha2-nistp256",
		"ecdh-sha2-nistp384", "ecdh-sha2-nistp521", "diffie-hellman-group-exchange-sha256",
		"diffie-hellman-group-exchange-sha1", "diffie-hellman-group18-sha512", "diffie-hellman-group16-sha512",
		"diffie-hellman-group14-sha256", "diffie-hellman-group14-sha1", "diffie-hellman-group1-sha1"}
)

// KeyExchange is how ssh and the target agree on the keys of a connection.
type KeyExchange struct {
	Name        string
	PostQuantum bool
	// Here and There say whether ssh and the server of the target offer a post-quantum method.
	Here, There bool
}

// KeyExchange asks over a connection of its own that ends before any login: ssh knows no host key for it, and so
// trusts none. It changes no file of the user and never asks for anything, also not on the way through a jump host.
// The error says why it cannot be told, and quotes nothing.
func (s SSH) KeyExchange(ctx context.Context) (KeyExchange, error) {
	program, err := s.program()
	if err != nil {
		return KeyExchange{}, errors.New("ssh cannot be started for it")
	}
	config, err := s.quietConfig()
	if err != nil {
		return KeyExchange{}, errors.New("qcrew cannot write a temporary file")
	}
	defer os.Remove(config)
	ctx, cancel := context.WithTimeout(ctx, kexTimeout)
	defer cancel()
	said := s.probe(ctx, program, config, true)
	// ssh before 8.5 does not know the option and has no such command to turn off.
	if strings.Contains(strings.ToLower(said), "bad configuration option: knownhostscommand") {
		said = s.probe(ctx, program, config, false)
	}
	k, err := parseKeyExchange(said)
	if err != nil && ctx.Err() != nil {
		err = errors.New("there was no answer in time")
	}
	return k, err
}

// quietConfig writes a configuration that puts what must not happen before that of the user. Unlike options on the
// command line, it also holds for the ssh that ssh starts for a jump host.
func (s SSH) quietConfig() (string, error) {
	lines := []string{"BatchMode yes", "NumberOfPasswordPrompts 0", "StrictHostKeyChecking yes", "UpdateHostKeys no",
		"ControlMaster no", "ControlPath none", "AddKeysToAgent no", "PermitLocalCommand no", "ForwardAgent no",
		// Only the target is to tell its key exchange.
		"LogLevel ERROR"}
	if s.Config != "" {
		// Not included: ssh is stricter about the rights of an included file than about one named with -F, and that of
		// Git for Windows takes a path with a drive letter for a relative one.
		data, err := os.ReadFile(s.Config)
		if err != nil {
			return "", err
		}
		lines = append(lines, string(data))
	} else {
		// shortcut: the file of the system is taken to be in the usual place, add others if an ssh reads another.
		lines = append(lines, `Include "~/.ssh/config"`, `Include "/etc/ssh/ssh_config"`)
		if data := os.Getenv("ProgramData"); runtime.GOOS == "windows" && data != "" {
			lines = append(lines, `Include "`+filepath.ToSlash(filepath.Join(data, "ssh", "ssh_config"))+`"`)
		}
	}
	f, err := os.CreateTemp("", "qcrew-kex-*.conf")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(strings.Join(lines, "\n") + "\n")
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	// ssh hands the path to a shell for a jump host, without quotes.
	// shortcut: a temporary folder with a space in its path hides targets behind a jump host.
	return filepath.ToSlash(f.Name()), nil
}

// probe returns what ssh logs until it refuses the host key.
func (s SSH) probe(ctx context.Context, program, config string, knownHostsCommand bool) string {
	args := []string{"-F", config, "-S", "none"}
	options := []string{"LogLevel=DEBUG2", "UserKnownHostsFile=none", "GlobalKnownHostsFile=none",
		"VerifyHostKeyDNS=no", "NoHostAuthenticationForLocalhost=no", "PreferredAuthentications=none",
		"RemoteCommand=none"}
	if knownHostsCommand {
		options = append(options, "KnownHostsCommand=none")
	}
	for _, o := range options {
		args = append(args, "-o", o)
	}
	cmd := exec.CommandContext(ctx, program, append(args, "-T", "--", s.Target, "exit")...)
	said := head{max: maxAnswer}
	cmd.Env, cmd.Stderr, cmd.WaitDelay = environ(), &said, pipeGrace
	background(cmd)
	killTree(cmd)
	_ = cmd.Run() // it always fails
	return said.String()
}

// parseKeyExchange reads the debug output of ssh -o LogLevel=DEBUG2.
func parseKeyExchange(said string) (KeyExchange, error) {
	var k KeyExchange
	var side *bool
	for line := range strings.Lines(said) {
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "debug2: local client KEXINIT proposal":
			side = &k.Here
		case line == "debug2: peer server KEXINIT proposal":
			side = &k.There
		case side != nil && strings.HasPrefix(line, "debug2: KEX algorithms: "):
			offered := strings.Split(strings.TrimPrefix(line, "debug2: KEX algorithms: "), ",")
			*side = slices.ContainsFunc(offered, func(name string) bool { return slices.Contains(postQuantum, name) })
			side = nil
		case strings.HasPrefix(line, "debug1: kex: algorithm: "):
			k.Name = strings.TrimPrefix(line, "debug1: kex: algorithm: ")
		}
	}
	k.PostQuantum = slices.Contains(postQuantum, k.Name)
	switch {
	case k.PostQuantum || slices.Contains(classical, k.Name):
		return k, nil
	case k.Name == "(no match)":
		return KeyExchange{}, errors.New("the two sides have no key exchange method in common")
	case k.Name != "":
		return KeyExchange{}, errors.New("qcrew does not know the method they use")
	}
	return KeyExchange{}, errors.New("ssh ended before the key exchange, without asking for anything")
}
