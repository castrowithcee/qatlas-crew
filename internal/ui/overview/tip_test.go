package overview

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look/looktest"
)

func TestTooltipsNameTheirKeys(t *testing.T) {
	f := start(t, 100, 34, many(15))
	f.load()
	looktest.WantRule(t, f.model, map[looktest.Case]int{})
	looktest.WantKeyTip(t, f.model, "Refresh", "r")
}
