package ui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

// isolate keeps Git, ssh and the snippets away from those of the person who runs
// the tests, and returns the home folder.
func isolate(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME"} {
		t.Setenv(name, home)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	for _, name := range []string{"SSH_AUTH_SOCK", "GIT_SSH", "GIT_SSH_COMMAND", "GIT_ASKPASS", "SSH_ASKPASS"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	return home
}

// remoteRepo is an empty repository on this device.
func remoteRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", "-b", "main", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return dir
}

// sourcesDevice is a window with the settings at the snippet sources.
func sourcesDevice(t *testing.T, width, height int) (*fixture, string) {
	t.Helper()
	dir := filepath.Join(isolate(t), ".qatlas", "snippets")
	f, _ := startSettings(t, width, height, "format: 1\n")
	f.model.side.SnippetsDir = dir
	return f, dir
}

func (f *fixture) openSources() {
	f.t.Helper()
	f.model.openSettingsAt(slices.IndexFunc(settingsSections, func(s settingsSection) bool { return s.name == sectionSnippets }))
	f.send(wakeMsg{})
	f.screen() // drawn once, as a person sees it before the first key
}

func (f *fixture) wantScreen(parts ...string) {
	f.t.Helper()
	screen := f.screen()
	for _, part := range parts {
		if !strings.Contains(screen, part) {
			f.t.Errorf("the screen lacks %q:\n%s", part, screen)
		}
	}
}

// wantBelow is wantScreen for what a long address of a source moves below the visible part.
func (f *fixture) wantBelow(part string) {
	f.t.Helper()
	for range 5 {
		if strings.Contains(f.screen(), part) {
			return
		}
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: f.model.width / 2, Y: f.model.height / 2})
	}
	f.wantScreen(part)
}

func (f *fixture) clickFirst(label string) {
	f.t.Helper()
	for y, line := range strings.Split(f.screen(), "\n") {
		if before, _, ok := strings.Cut(line, label); ok {
			f.tap(f.model.method.StringWidth(before), y)
			f.settle()
			return
		}
	}
	f.t.Fatalf("nothing reads %q", label)
}

func ownSnippet(t *testing.T, dir, name string) {
	t.Helper()
	source, err := snippets.NewSource(filepath.Join(dir, ownSource))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Add(snippets.Snippet{Name: name, Command: "echo " + name}); err != nil {
		t.Fatal(err)
	}
}

// sourceWays stands in for the ways to a remote: provided sources lead to a local
// repository, and access can be missing until it is given.
type sourceWays struct {
	snippetsource.Folder
	local  string // used instead of every address on a server
	locked bool   // until a token is stored or a deploy key asked for again
	tokens []string
}

func (w *sourceWays) Add(e snippetsync.Entry) error {
	if w.local != "" && strings.HasPrefix(e.Address, "https://") {
		e.Address = w.local
	}
	return w.Folder.Add(e)
}

func (w *sourceWays) Connect(ctx context.Context, name, address string) error {
	if w.locked {
		return snippetsync.ErrNoAccess
	}
	if w.local != "" {
		address = w.local
	}
	return w.Folder.Connect(ctx, name, address)
}

func (w *sourceWays) SetToken(_ context.Context, _, _ string, token []byte) error {
	w.tokens, w.locked = append(w.tokens, string(token)), false
	return nil
}

func TestConnectFromSettingsReachesAnotherDevice(t *testing.T) {
	bare := remoteRepo(t)
	f, dir := sourcesDevice(t, wide, 30)
	ownSnippet(t, dir, "greet")
	f.openSources()
	f.wantScreen("Your snippets", "~/.qatlas/snippets/mine", "Connect repository", "Run button")
	f.press("up", "enter")
	f.send(tea.PasteMsg{Content: bare})
	f.press("ctrl+s")
	f.wantScreen("Connected.", "Sync now", "Disconnect")

	second, _ := sourcesDevice(t, wide, 30)
	second.openSources()
	second.press("up", "enter")
	second.send(tea.PasteMsg{Content: bare})
	second.press("ctrl+s", "esc")
	second.model.showSnippets(second.paneIDs()[0])
	second.send(wakeMsg{})
	second.wantScreen("greet")
}

func TestSwitchingASourceShowsInTheList(t *testing.T) {
	bare := remoteRepo(t)
	other, otherDir := sourcesDevice(t, wide, 30)
	ownSnippet(t, otherDir, "from-team")
	other.openSources()
	other.press("up", "enter")
	other.send(tea.PasteMsg{Content: bare})
	other.press("ctrl+s")

	f, _ := sourcesDevice(t, wide, 40)
	f.model.sources.wrap = func(in snippetsource.Folder) snippetsource.Folder { return &sourceWays{Folder: in, local: bare} }
	f.openSources()
	found := func() bool {
		f.model.showSnippets(f.paneIDs()[0])
		f.send(tea.PasteMsg{Content: "from-team"})
		out := strings.Contains(f.screen(), "echo from-team")
		f.press("esc")
		f.openSources()
		return out
	}
	if found() {
		t.Fatal("a source that is off shows")
	}
	f.clickText("○ Off")
	f.wantScreen("● On")
	if !found() {
		t.Error("the source that was turned on does not show")
	}
	f.clickFirst("● On") // the last one is that of the run button
	f.wantScreen("○ Off")
	if found() {
		t.Error("the source that was turned off shows")
	}
}

func TestAccessByTokenAndDeployKey(t *testing.T) {
	bare := remoteRepo(t)
	f, _ := sourcesDevice(t, wide, 40)
	w := &sourceWays{local: bare, locked: true}
	f.model.sources.wrap = func(in snippetsource.Folder) snippetsource.Folder { w.Folder = in; return w }
	f.openSources()
	f.press("up", "enter")
	f.send(tea.PasteMsg{Content: "https://example.invalid/me/snippets.git"})
	f.press("ctrl+s")
	f.wantScreen("may not open the repository", "Token", "Deploy key")

	f.clickText("Deploy key")
	f.wantScreen("ssh-ed25519", "Copy key", "Check again")

	secret := make([]byte, 12)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(secret)
	f.clickText("Token")
	f.send(tea.PasteMsg{Content: token})
	if strings.Contains(f.screen(), token[:8]) {
		t.Fatalf("the token shows:\n%s", f.screen())
	}
	f.press("ctrl+s")
	if !slices.Equal(w.tokens, []string{token}) {
		t.Fatal("the token did not reach the store")
	}
	f.wantScreen("Connected.")
	if strings.Contains(f.screen(), token[:8]) {
		t.Fatalf("the token shows:\n%s", f.screen())
	}
}

func TestNoNetworkSaysWhyAndKeepsTheSnippets(t *testing.T) {
	f, dir := sourcesDevice(t, wide, 40)
	ownSnippet(t, dir, "greet")
	f.openSources()
	f.press("up", "enter")
	f.send(tea.PasteMsg{Content: "https://127.0.0.1:1/me/snippets.git"}) // nothing listens there
	f.press("ctrl+s")
	f.wantScreen("cannot be reached", "Try again")
	f.press("esc", "esc")
	f.model.showSnippets(f.paneIDs()[0])
	f.send(wakeMsg{})
	f.wantScreen("greet")
}

func TestSourcesByKeyboard(t *testing.T) {
	f, _ := sourcesDevice(t, wide, 30)
	f.openSources()
	section := f.page().section
	f.press("up")
	if !f.page().inSources {
		t.Fatal("up does not lead into the sources")
	}
	f.press("tab")
	if f.page().section != section {
		t.Fatal("tab left the section from within the sources")
	}
	f.press("up", "up")
	if f.page().inSources {
		t.Fatal("up above the first button stays in the sources")
	}
	f.press("tab")
	if f.page().section == section || f.model.sources.open {
		t.Error("tab does not leave the section and close the panel")
	}
}

func TestSourcesScreens(t *testing.T) {
	for name, size := range map[string][2]int{"settings_snippets_wide": {wide, 30}, "settings_snippets_narrow": {40, 30}} {
		t.Run(name, func(t *testing.T) {
			f, _ := sourcesDevice(t, size[0], size[1])
			f.openSources()
			f.snapshot(name)
			f.press("up", "enter")
			f.snapshot(name + "_connect")
		})
	}
}
