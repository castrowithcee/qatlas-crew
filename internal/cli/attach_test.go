package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

func TestEveryKeptPromptIsNamed(t *testing.T) {
	var out strings.Builder
	sayKept(&ui.Prompts{Kept: []string{"/a.md", "/b.md"}, Lost: errors.New("disk full")}, &out)
	want := "Your unsaved prompt text is kept in /a.md\nYour unsaved prompt text is kept in /b.md\n" +
		"Your unsaved prompt text could not be kept: disk full\n"
	if out.String() != want {
		t.Errorf("said %q", out.String())
	}
}
