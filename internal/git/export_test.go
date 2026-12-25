package git

import (
	"testing"
	"time"
)

// ShortDelay shortens the time a git that has ended gets to close its pipes.
func ShortDelay(t *testing.T, d time.Duration) {
	old := killDelay
	killDelay = d
	t.Cleanup(func() { killDelay = old })
}
