package release

import (
	"testing"
)

func TestChannels(t *testing.T) {
	i := install(t, []byte(oldProgram))
	want := func(preview bool, latest string, newer bool) {
		t.Helper()
		i.up.Preview(preview)
		got, isNewer, err := i.up.Check(t.Context())
		if err != nil || got != latest || isNewer != newer {
			t.Errorf("preview %t: %s, %v, %v, want %s, %v", preview, got, isNewer, err, latest, newer)
		}
	}
	i.server.Publish(newVersion, []byte("x"))
	want(false, newVersion, true)
	want(true, newVersion, true)
	i.server.Publish("v0.0.3-rc.1", []byte("x"))
	want(false, newVersion, true)
	want(true, "v0.0.3-rc.1", true)
	i.server.Publish("v0.0.3", []byte("x"))
	want(false, "v0.0.3", true)
	want(true, "v0.0.3", true)
}

// Going back from preview never offers an older version.
func TestBackToStable(t *testing.T) {
	i := install(t, []byte(oldProgram))
	i.server.Publish(newVersion, []byte("x"))
	i.server.Publish("v0.0.3-rc.1", []byte("x"))
	up, err := newUpdater(i.server.API(), i.server.Key(), "v0.0.3-rc.1", i.program())
	if err != nil {
		t.Fatal(err)
	}
	if latest, newer, err := up.Check(t.Context()); err != nil || newer || latest != newVersion {
		t.Errorf("stable after a release candidate: %s, %v, %v", latest, newer, err)
	}
}
