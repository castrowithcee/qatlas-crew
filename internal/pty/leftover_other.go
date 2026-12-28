//go:build !linux && !darwin && !windows

package pty

const (
	endStages = 0
	killPoll  = 0
)

func running(ProcessID) bool             { return false }
func signalLeftover(ProcessID, int) bool { return false }

func findLeftovers(string, map[string][]ProcessID) ([]Leftover, error) { return nil, ErrUnsupported }
