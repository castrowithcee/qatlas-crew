package server

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

func TestPaneEnvironment(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	s.opts.Session = "work"
	c := s.connect()
	var made api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{Launch: api.Launch{Env: []string{"QCREW_PANE_ID=forged", "A=b"}}}, &made)
	got := pty.BuildEnv([]string{"QCREW_SESSION=outer", "QCREW_TAB_ID=outer"}, starter.next(t).opts.Env, "")
	all, _ := json.Marshal(got)
	if qcrewProgram == "" || !slices.Contains(got, "QCREW_BIN_PATH="+qcrewProgram) {
		t.Errorf("the pane does not name the program: %s", all)
	}
	for _, want := range []string{
		"A=b", "QCREW_SESSION=work", "QCREW_SPACE_ID=" + string(made.Space),
		"QCREW_TAB_ID=" + string(made.Tab), "QCREW_PANE_ID=" + string(made.Pane),
	} {
		if !strings.Contains(string(all), `"`+want+`"`) {
			t.Errorf("missing %s in %s", want, all)
		}
	}
	for _, no := range []string{"forged", "outer"} {
		if strings.Contains(string(all), no) {
			t.Errorf("%s got through: %s", no, all)
		}
	}
}
