package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestMethodsMatchTable(t *testing.T) {
	listed := map[string]bool{}
	for _, m := range api.Methods {
		listed[m.Name] = true
		if methods[m.Name] == nil {
			t.Errorf("api.Methods lists %s, which has no handler in the server", m.Name)
		}
	}
	for name := range methods {
		if !listed[name] {
			t.Errorf("add %s to api.Methods in internal/api/table.go", name)
		}
	}
}
