package server

// ownSocket is never asked for: Windows has no link to an SSH agent.
func ownSocket(string, int) bool { return false }
