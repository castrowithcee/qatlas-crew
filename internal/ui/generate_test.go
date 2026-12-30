package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/secretfill"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// fakeSecret is a value nobody can take for a real one, of the length that was asked for.
func fakeSecret(o secretfill.Options) (string, error) {
	n := o.Length
	switch o.Format {
	case secretfill.UUID:
		n = 36
	case secretfill.Hex:
		n *= 2
	}
	return strings.Repeat("x", n), nil
}

func secretSide(narrow bool) *Sidebar {
	side := &Sidebar{NewSecret: fakeSecret}
	if !narrow {
		side.Narrow = func() int { return 0 }
	}
	return side
}

func startSecrets(t *testing.T, width, height int, agent string) (*fixture, *Sidebar) {
	t.Helper()
	side := secretSide(width < 60)
	f := startSide(t, width, height, side, nil)
	if agent != "" {
		id := f.paneIDs()[0]
		f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Agent: agent})
		f.settle()
	}
	f.server.Requests()
	return f, side
}

// generate opens the window for the terminal through the list of actions.
func (f *fixture) generate() *generateWindow {
	f.t.Helper()
	if ids := f.actions(generateCommand); !slices.Contains(ids, "generate") {
		f.t.Fatalf("the list finds %q", ids)
	}
	f.press("enter")
	w, ok := f.model.pop.(*generateWindow)
	if !ok {
		f.t.Fatalf("no window, %T", f.model.pop)
	}
	return w
}

func TestGenerateIntoATerminalNeverSends(t *testing.T) {
	for agent, into := range map[string]string{"": "shell", "claude": "claude"} {
		f, _ := startSecrets(t, wide, 30, agent)
		w := f.generate()
		if w.label != "Insert into "+into || w.agent != agent {
			t.Errorf("%q: label %q, warns about %q", agent, w.label, w.agent)
		}
		f.requests()
		f.press("enter")
		if f.model.pop != nil {
			t.Fatal("the window stays")
		}
		pasted := 0
		for _, r := range f.requests() {
			if strings.HasPrefix(r, api.MethodPanePaste) {
				pasted++
				if !strings.Contains(r, strings.Repeat("x", 32)) || strings.Contains(r, `\n`) || strings.Contains(r, `\r`) {
					t.Error("not the value alone was pasted")
				}
			} else if strings.HasPrefix(r, "pane.send") {
				t.Errorf("something was sent: %s", strings.Fields(r)[0])
			}
		}
		if pasted != 1 {
			t.Errorf("%d pastes", pasted)
		}
	}
}

func TestGenerateKindsAndLengths(t *testing.T) {
	f, side := startSecrets(t, wide, 40, "")
	w := f.generate()
	for _, c := range []struct {
		part string
		n    int
	}{
		{genKind + "Hex", 64}, {genChip + "16", 32}, {genKind + "Base64", 16}, {genKind + "UUID", 36},
		{genKind + "Password", 16}, {genChip + "48", 48},
	} {
		w.press(f.model, c.part)
		if len(w.value) != c.n {
			t.Errorf("%s: %d characters, want %d", c.part, len(w.value), c.n)
		}
	}
	w.focus = genLength
	f.press("backspace", "backspace")
	if w.value != "" || w.problem == "" {
		t.Error("no length is taken as one")
	}
	f.send(tea.PasteMsg{Content: "100"})
	if len(w.value) != 100 || w.problem != "" {
		t.Errorf("free length: %d characters, %q", len(w.value), w.problem)
	}
	w.press(f.model, genKind+"Hex")
	if side.SecretKind != int(secretfill.Hex) || side.SecretLength != 100 {
		t.Errorf("remembered kind %d length %d", side.SecretKind, side.SecretLength)
	}
}

func TestGenerateKeepsNoValue(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sidebar.json")
	side, err := LoadSidebar(file)
	if err != nil {
		t.Fatal(err)
	}
	side.Narrow, side.NewSecret = func() int { return 0 }, fakeSecret
	f := startSide(t, wide, 30, side, nil)
	w := f.generate()
	w.press(f.model, genChip+"24")
	value := strings.Repeat("x", 24)
	w.act(f.model, genCopy)
	f.send(wakeMsg{})
	if !slices.Contains(f.local, value) {
		t.Error("Copy did not copy")
	}
	if f.model.pop == nil || strings.Contains(f.model.hint.said(), value) {
		t.Error("the window closed or the hint names the value")
	}
	f.press("esc")
	kept, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(kept), "xxxx") || !strings.Contains(string(kept), strconv.Itoa(24)) {
		t.Errorf("state file: %s", kept)
	}
}

func TestGenerateWindowSnapshots(t *testing.T) {
	for name, width := range map[string]int{"generate": wide, "generate_narrow": 40} {
		f, _ := startSecrets(t, width, 30, "claude")
		if width == wide {
			f.generate()
		} else {
			f.model.generateInto(f.paneIDs()[0])
		}
		f.snapshot(name)
	}
}

const fakeEnv = "DOMAIN=shop.example.com\nPOSTGRES_USER=shop\nPOSTGRES_PASSWORD=\nSESSION_SECRET=changeme\nSMTP_FROM=\n"

func TestFillValuesWindow(t *testing.T) {
	fields, err := secretfill.Find(fakeEnv)
	if err != nil {
		t.Fatal(err)
	}
	for name, width := range map[string]int{"fill_values": wide, "fill_values_narrow": 40} {
		f, _ := startSecrets(t, width, 30, "")
		var got []string
		w := f.fillWindow(fields, func(values []string) { got = values })
		f.snapshot(name)
		if w.marked() != 2 {
			t.Errorf("%d marked", w.marked())
		}
		w.press(f.model, fillKind+"0")
		w.press(f.model, fillLen+"1")
		if len(w.rows[0].value) != 64 || w.rows[1].opts.Length != 48 {
			t.Errorf("kind gives %d characters, length %d", len(w.rows[0].value), w.rows[1].opts.Length)
		}
		f.press("enter")
		if len(got) != len(fields) || got[0] == "" || got[1] == "" || got[2] != "" {
			t.Errorf("filled %d places", len(got))
		}
	}
}

func (f *fixture) fillWindow(fields []secretfill.Field, take func([]string)) *fillWindow {
	f.t.Helper()
	return f.model.showFill(".env", fields, func(_ *Model, v []string) { take(v) }, func(*Model) bool { return false })
}
