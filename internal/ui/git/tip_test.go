package git

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look/looktest"
)

func TestTooltipsNameTheirKeys(t *testing.T) {
	f := opened(t, 110, 20, longRepo())
	f.rule()
	looktest.WantKeyTip(t, f.model, "Stage", "space")
}
