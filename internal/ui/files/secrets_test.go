package files

import (
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/secretfill"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const (
	envSample     = "# Settings of the shop\nDOMAIN=shop.example.com\nPOSTGRES_USER=shop\nPOSTGRES_PASSWORD=\nSESSION_SECRET=changeme\nSMTP_FROM=\n"
	composeSample = "services:\n  db:\n    image: postgres:18\n    environment:\n      POSTGRES_USER: shop\n" +
		"      POSTGRES_PASSWORD:\n    volumes:\n      - db-data:/var/lib/postgresql\n  cache:\n" +
		"    image: valkey/valkey:9\n    environment:\n      - CACHE_TOKEN=changeme\n\nvolumes:\n  db-data:\n"
)

// Values are of one character, so that none of them looks like a secret, even in the output of a failed test.
var fakeValue = regexp.MustCompile(`z{8,}`)

func secretEditing(t *testing.T, content string) *fixture {
	t.Helper()
	d := newDisk()
	d.folders[key(d.root, "")] = []api.FileEntry{file(mainGo)}
	d.files[key(d.root, mainGo)] = text(content)
	f := editing(t, 100, 30, d, mainGo)
	f.side.NewSecret = func(secretfill.Options) (string, error) { return strings.Repeat("z", 12), nil }
	return f
}

func (f *fixture) is(want string) {
	f.t.Helper()
	if got := fakeValue.ReplaceAllString(f.text(), "<v>"); got != want {
		f.t.Errorf("text %q, want %q", got, want)
	}
}

func TestGenerateInTheEditor(t *testing.T) {
	f := secretEditing(t, "KEY=old\n")
	f.click("Generate")
	f.see("Another", "Copy", "Insert")
	f.press(enter)
	f.is("<v>KEY=old\n")
	f.press(undo)
	f.is("KEY=old\n")
	f.press(ctrl('a'))
	f.click("Generate")
	f.click("Replace selection")
	f.is("<v>")
	f.press(undo)
	f.is("KEY=old\n")
}

func TestFillValuesInTheEditor(t *testing.T) {
	for name, c := range map[string]struct {
		content, want string
	}{
		"env": {envSample, "# Settings of the shop\nDOMAIN=shop.example.com\nPOSTGRES_USER=shop\n" +
			"POSTGRES_PASSWORD=<v>\nSESSION_SECRET=<v>\nSMTP_FROM=\n"},
		"compose": {composeSample, strings.Replace(strings.Replace(composeSample, "PASSWORD:\n", "PASSWORD: <v>\n", 1),
			"changeme", "<v>", 1)},
	} {
		t.Run(name, func(t *testing.T) {
			f := secretEditing(t, c.content)
			f.click("Fill values")
			f.see("Nothing is saved yet", "Fill 2 values")
			f.press(enter)
			f.is(c.want)
			f.see("2 values filled, not saved yet")
			f.press(undo)
			f.is(c.content)
		})
	}
}

func TestSecretEntriesOfTheTextMenu(t *testing.T) {
	f := secretEditing(t, envSample)
	x, y := f.at("DOMAIN")
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseRight, X: x, Y: y})
	f.send(tea.MouseReleaseMsg{Button: tea.MouseRight, X: x, Y: y})
	f.see("Generate...", "Fill values...")
	f.click("Fill values...")
	f.see("Nothing is saved yet")
}
