package files

import (
	"encoding/json"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestFileMenuPaths(t *testing.T) {
	f := opened(t, 90, 24, demo())
	var asked []api.PathAt
	f.server.Answer(api.MethodPathOf, func(raw json.RawMessage) (any, string) {
		asked = append(asked, decode[api.PathAt](raw))
		return api.FullPath{Path: "/work/demo/main.go"}, ""
	})
	f.rightClick("main.go")
	f.see("Copy path", "Insert path into shell", "Rename", "Delete")
	f.click("Copy path")
	f.settle()
	if len(asked) != 1 || asked[0].Path != "main.go" || asked[0].Root != "/work/demo" || !f.copied {
		t.Errorf("asked %+v, copied %t", asked, f.copied)
	}
	x, y := f.at("main.go")
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}) // held: a long press
	f.settle()
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.click("Insert path into shell")
	if got := f.requests(); !slices.Contains(got, api.MethodPanePaste) {
		t.Errorf("insert asks for %q", got)
	}
}
