package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestSudoIsNotForWindows(t *testing.T) {
	c, _ := startServer(t, newFake()).attach(80, 24)
	c.wantCode(api.CodeSudoUnavailable, api.MethodSudoStart, api.SudoStart{Keep: api.SudoOnce})
}
