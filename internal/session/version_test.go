package session

import "testing"

func TestOlder(t *testing.T) {
	rising := []string{"v0.1.0", "v0.2.0-alpha.9", "v0.2.0-beta.1", "v0.2.0-rc.2", "v0.2.0-rc.10", "v0.2.0", "v0.2.1", "v0.10.0", "v1.0.0"}
	for i, a := range rising {
		for j, b := range rising {
			if got := Older(a, b); got != (i < j) {
				t.Errorf("Older(%s, %s) = %t", a, b, got)
			}
		}
	}
	for _, other := range []string{"", "dev", "0.1.0", "v0.1", "v0.0.0-pr.1", "v0.0.0", "v0.1.0-3-gabcdef0", "v0.1.0-dirty",
		"v0.1.0+1", "v0.1.0-rc", "v00.1.0", "v99999999999999999999.0.0", "v0.1.0\n"} {
		if Older(other, "v1.0.0") || Older("v0.0.1", other) {
			t.Errorf("%q is compared", other)
		}
	}
}
