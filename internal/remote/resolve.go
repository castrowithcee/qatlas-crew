package remote

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"unicode"
)

// Endpoint is what a destination stands for in the ssh configuration.
type Endpoint struct{ User, Host, Port string }

// Resolve asks "ssh -G" what the target stands for. It connects to nothing. The target may come from a file other
// programs write, so one with a character no name holds is refused before ssh sees it.
func (s SSH) Resolve(ctx context.Context) (Endpoint, error) {
	if strings.ContainsAny(s.Target, "'`\"$;&<>|(){}") || strings.ContainsFunc(s.Target, unicode.IsSpace) {
		return Endpoint{}, errors.New("not an SSH target")
	}
	s.Managed = false // nothing is written for a question to ssh
	program, err := s.program()
	if err != nil {
		return Endpoint{}, err
	}
	var args []string
	if s.Config != "" {
		args = []string{"-F", s.Config}
	}
	cmd := exec.CommandContext(ctx, program, append(args, "-G", "--", s.Target)...)
	cmd.Env = environ()
	cmd.WaitDelay = pipeGrace
	out := head{max: maxAnswer}
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return Endpoint{}, err
	}
	var e Endpoint
	for _, line := range strings.Split(out.String(), "\n") {
		switch key, value, _ := strings.Cut(strings.TrimSpace(line), " "); key {
		case "user":
			e.User = value
		case "hostname":
			e.Host = strings.ToLower(value)
		case "port":
			e.Port = value
		}
	}
	if e.Host == "" {
		return Endpoint{}, errors.New("ssh named no host")
	}
	return e, nil
}
