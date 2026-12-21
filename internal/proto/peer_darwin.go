package proto

import "golang.org/x/sys/unix"

// peerCred returns the user id of the process at the other end of a socket.
// LOCAL_PEERCRED is the record behind getpeereid.
func peerCred(fd int) (uint32, error) {
	x, err := unix.GetsockoptXucred(fd, unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return 0, err
	}
	return x.Uid, nil
}
