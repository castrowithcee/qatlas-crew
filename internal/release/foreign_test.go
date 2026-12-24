package release

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/testutil/testrelease"
)

func TestForeign(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) { testForeign(t, goos) })
	}
}

func testForeign(t *testing.T, goos string) {
	want := len(companions(goos))
	server := testrelease.New(t)
	server.PublishFor(goos, newVersion, []byte("the program"))
	find := func(installed, goos, key string) (*Foreign, error) {
		return findForeign(context.Background(), server.API(), key, newVersion, installed, goos, runtime.GOARCH)
	}
	// The version that runs here can be loaded, whatever is installed there.
	for installed, newer := range map[string]bool{"": false, "dev": false, "v0.0.1": false, "v0.0.3": true} {
		f, err := find(installed, goos, server.Key())
		if err != nil || f.Newer != newer {
			t.Fatalf("installed %q: %+v, %v", installed, f, err)
		}
		if newer {
			continue
		}
		bin, companions, err := f.Load(context.Background(), nil)
		if err != nil || string(bin) != "the program" || len(companions) != want {
			t.Fatalf("installed %q: %q, %d files, %v", installed, bin, len(companions), err)
		}
	}
	if _, err := find("", "plan9", server.Key()); err == nil {
		t.Error("a system without archive was accepted")
	}
	f, err := find("", goos, server.OtherKey())
	if err == nil {
		_, _, err = f.Load(context.Background(), nil)
	}
	if err == nil || !strings.Contains(err.Error(), "verify") {
		t.Error("a foreign signature was accepted:", err)
	}
	if _, err := findForeign(context.Background(), server.API(), server.Key(), "dev", "", "linux", "amd64"); !errors.Is(err, ErrDevelopment) {
		t.Error(err)
	}
}
