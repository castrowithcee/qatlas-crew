package remote

import (
	"fmt"
	"io"
)

// RunLogin is LoginCommand. ssh cannot share connections here, so no login is wrapped.
func RunLogin(_ []string, stderr io.Writer) int {
	fmt.Fprintln(stderr, "qcrew: "+LoginCommand+" is not used on Windows")
	return 2
}
