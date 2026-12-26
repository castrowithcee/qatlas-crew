package remote

import "os"

// LoginCommand is the hidden command that runs the command after it, a login, in a terminal of its own.
const LoginCommand = "ssh-login"

// Held wraps the command of Login so that the shared connection outlives the tab it was made in. What ssh starts to
// reach the target, for ProxyJump or ProxyCommand, would otherwise belong to the tab and end with it.
func Held(command []string) ([]string, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return append([]string{self, LoginCommand}, command...), nil
}
