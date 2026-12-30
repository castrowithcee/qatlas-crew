//go:build unix

package server

import (
	"io"
	"os"

	"github.com/castrowithcee/qatlas-crew/internal/testutil/rootsftp"
)

const (
	envRoot  = "QCREW_TEST_ROOT"
	slowName = rootsftp.Slow
)

func init() { systemPrograms["sftp"] = playSFTP }

// playSFTP stands in for the service with the rights of root, see rootsftp.
func playSFTP() error {
	return rootsftp.Serve(struct {
		io.Reader
		io.WriteCloser
	}{os.Stdin, os.Stdout}, os.Getenv(envRoot))
}
