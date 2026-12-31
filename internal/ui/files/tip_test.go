package files

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look/looktest"
)

func TestTooltipsNameTheirKeys(t *testing.T) {
	f := start(t, 90, 20, longDisk())
	f.listed()
	f.rule()
	looktest.WantKeyTip(t, f.model, "Find", "ctrl+f")
}
