package release

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/testutil/testrelease"
)

func TestNews(t *testing.T) {
	server := testrelease.New(t)
	long := "## v1.1.0\n" + strings.Repeat("- more\n", newsLimit)
	server.Publish("v1.1.0", []byte("program"), func(a map[string][]byte) { a[newsAsset] = []byte(long) })
	server.Publish("v1.2.0", []byte("program"))
	up, err := newUpdater(server.API(), server.Key(), "v1.0.0", "/nowhere/bin/qcrew")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := up.News(context.Background(), "v1.1.0"); err != nil || got != long[:newsLimit] {
		t.Errorf("%d bytes, %v", len(got), err)
	}
	for _, version := range []string{"v1.2.0", "v1.3.0"} {
		if got, err := up.News(context.Background(), version); err == nil {
			t.Errorf("%s has news: %q", version, got)
		}
	}
}
