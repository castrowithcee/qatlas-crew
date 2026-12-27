package ui

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// syncDevice is a window on a machine of its own whose collection is connected to bare.
func syncDevice(t *testing.T, bare string) (*fixture, string) {
	t.Helper()
	f, dir := sourcesDevice(t, wide, 40)
	manager, err := f.model.snippetManager()
	if err != nil {
		t.Fatal(err)
	}
	if a := manager.Connect(context.Background(), bare); a.Outcome != snippetsource.Connected {
		t.Fatalf("not connected: %v", a.Problem)
	}
	f.model.side.SnippetSync = true
	// Whatever was just transferred counts as old, so that every start transfers.
	f.model.sources.sync.now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	return f, dir
}

// waits records the waits the model asks for.
func (f *fixture) waits() *[]time.Duration {
	out := &[]time.Duration{}
	f.model.after = func(d time.Duration, _ func(time.Time) tea.Msg) tea.Cmd {
		*out = append(*out, d)
		return nil
	}
	return out
}

func (f *fixture) startSync() {
	f.run(f.model.startSnippetSync())
}

func (f *fixture) due() {
	f.send(syncDueMsg{f.model.sources.sync.timer})
}

func (f *fixture) openedList() string {
	f.model.showSnippets(f.paneIDs()[0])
	f.send(wakeMsg{})
	return f.screen()
}

func TestSnippetArrivesOnTheOtherDeviceAtItsStart(t *testing.T) {
	bare := remoteRepo(t)
	one, dir := syncDevice(t, bare)
	two, _ := syncDevice(t, bare)
	ownSnippet(t, dir, "greet")
	one.model.syncSnippetsSoon() // as after saving it
	one.send(wakeMsg{})
	two.startSync()
	if screen := two.openedList(); !strings.Contains(screen, "echo greet") {
		t.Fatalf("it did not arrive:\n%s", screen)
	}
}

func TestSavingAndDeletingAreTransferred(t *testing.T) {
	bare := remoteRepo(t)
	for _, kind := range []string{snippets.KindCommand, kindScript} {
		t.Run(kind, func(t *testing.T) {
			f, _ := syncDevice(t, bare)
			f.waits()
			there := func() bool {
				other, _ := syncDevice(t, bare)
				return strings.Contains(other.openedList(), "greet")
			}
			f.newOf(kind)
			f.formTo(partName)
			f.put("greet")
			if kind == kindScript {
				f.formTo(partFile)
				f.put("greet.sh")
			}
			f.formTo(partText)
			f.put("echo hello")
			f.save()
			if !there() {
				t.Fatal("what was saved did not arrive")
			}
			b := f.model.readSnippets(f.client.Focused())
			f.model.askDeleteSnippet(b, b.all[0])
			f.press("enter")
			if there() {
				t.Error("what was deleted is still there")
			}
		})
	}
}

// newOf opens the form for a new snippet of a kind.
func (f *fixture) newOf(kind string) {
	f.model.editSnippet(f.model.readSnippets(f.client.Focused()), nil)
	f.model.View()
	f.pressPart("kind:" + kind)
}

func TestNoSourceStartsNothing(t *testing.T) {
	f, dir := sourcesDevice(t, wide, 30)
	f.model.side.SnippetSync = true
	ownSnippet(t, dir, "greet")
	waits := f.waits()
	f.startSync()
	if !slices.Equal(*waits, []time.Duration{syncEvery}) {
		t.Errorf("waits %v", *waits)
	}
	if _, err := os.Stat(dir + "/local/crew-sync.lock"); err == nil {
		t.Error("it began a transfer")
	}
}

func TestNetworkGoneIsSaidInTheSettingsOnlyAndRecovers(t *testing.T) {
	bare := remoteRepo(t)
	f, dir := syncDevice(t, bare)
	waits := f.waits()
	away := bare + ".away"
	if err := os.Rename(bare, away); err != nil {
		t.Fatal(err)
	}
	ownSnippet(t, dir, "greet")
	f.startSync()
	f.due()
	f.due()
	if !slices.Equal(*waits, []time.Duration{syncFirst, 2 * syncFirst, 4 * syncFirst}) {
		t.Errorf("waits %v", *waits)
	}
	if screen := f.openedList(); !strings.Contains(screen, "greet") {
		t.Errorf("the snippets are gone:\n%s", screen)
	}
	f.lacks("It failed.")
	f.press("esc")
	f.openSources()
	f.wantScreen("It failed.")

	if err := os.Rename(away, bare); err != nil {
		t.Fatal(err)
	}
	*waits = nil
	f.due()
	if !slices.Equal(*waits, []time.Duration{syncEvery}) {
		t.Errorf("waits %v", *waits)
	}
	f.lacks("It failed.") // the open panel has read again
	f.wantScreen("Up to date")
}

func TestOneWindowTransfersAtATime(t *testing.T) {
	bare := remoteRepo(t)
	f, dir := syncDevice(t, bare)
	ownSnippet(t, dir, "greet")
	waits := f.waits()
	release, ok := lockSync(dir)
	if !ok {
		t.Fatal("not locked")
	}
	f.startSync()
	if _, again, _ := store.TryLock(dir + "/local/crew-sync.lock"); again {
		t.Error("the lock was taken twice")
	}
	if !slices.Equal(*waits, []time.Duration{syncBusy}) {
		t.Errorf("waits %v", *waits)
	}
	folder, err := snippetsync.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st, err := folder.State(context.Background(), ownSource); err != nil || !st.Pending {
		t.Fatalf("transferred beside the other window: %+v %v", st, err)
	}
	release()
	f.due()
	if st, err := folder.State(context.Background(), ownSource); err != nil || st.Pending {
		t.Errorf("not transferred: %+v %v", st, err)
	}
}

// hanging never ends a transfer by itself.
type hanging struct {
	snippetsource.Folder
	entered chan struct{}
}

func (h hanging) Sync(ctx context.Context, _ string) error {
	close(h.entered)
	<-ctx.Done()
	return ctx.Err()
}

func TestStartAndEndDoNotWaitForATransfer(t *testing.T) {
	f, dir := syncDevice(t, remoteRepo(t))
	entered := make(chan struct{})
	f.model.sources.manager = nil
	f.model.sources.wrap = func(in snippetsource.Folder) snippetsource.Folder { return hanging{in, entered} }
	ownSnippet(t, dir, "greet")
	cmd := f.model.startSnippetSync()
	ended := make(chan tea.Msg, 1)
	go func() { ended <- cmd() }()
	select {
	case <-entered:
	case <-time.After(deadline):
		t.Fatal("no transfer")
	}
	if screen := f.openedList(); !strings.Contains(screen, "greet") {
		t.Errorf("the list waits:\n%s", screen)
	}
	f.model.stopSnippetSync()
	select {
	case <-ended:
	case <-time.After(deadline):
		t.Fatal("the transfer goes on")
	}
}

func TestOpenListFollowsTheFolder(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, ownSnippets)
	dir := strings.TrimSuffix(path, ".yaml")
	f.openSnippets()
	f.send(tea.PasteMsg{Content: "s"})
	chosen := f.goList().chosen
	ownSnippet(t, dir, "zz-status")
	f.send(lookDueMsg{f.model.watched})
	f.wantScreen("zz-status")
	if got := f.goList(); got.input.String() != "s" || got.chosen != chosen {
		t.Errorf("search %q, chosen %q, want %q", got.input.String(), got.chosen, chosen)
	}

	f.clickText("Edit")
	form := f.model.pop
	ownSnippet(t, dir, "later")
	f.send(wakeMsg{})
	if f.model.pop != form || f.model.watched != nil {
		t.Error("the form is disturbed")
	}
}

func TestOfferOfQatlas(t *testing.T) {
	bare := remoteRepo(t)
	other, otherDir := sourcesDevice(t, wide, 30)
	ownSnippet(t, otherDir, "useful")
	manager, err := other.model.snippetManager()
	if err != nil {
		t.Fatal(err)
	}
	if a := manager.Connect(context.Background(), bare); a.Outcome != snippetsource.Connected {
		t.Fatalf("not connected: %v", a.Problem)
	}

	for name, width := range map[string]int{"wide": wide, "narrow": 40} {
		t.Run(name, func(t *testing.T) {
			f, path, _ := snipping(t, width, 30, ownSnippets)
			isolate(t)
			file := path + ".sidebar.json"
			f.model.side.file = file
			f.openSnippets()
			f.wantScreen(offerText, offerOn)
			f.send(tea.PasteMsg{Content: "disk"})
			f.lacks(offerOn)
			f.press("esc")
			f.openSnippets()
			f.on("offer:close")
			f.lacks(offerOn)
			side, err := LoadSidebar(file)
			if err != nil || !side.SnippetOfferClosed {
				t.Errorf("remembered %v, %v", side, err)
			}
		})
	}

	f, _, _ := snipping(t, wide, 30, ownSnippets)
	isolate(t)
	f.model.sources.wrap = func(in snippetsource.Folder) snippetsource.Folder { return &sourceWays{Folder: in, local: bare} }
	f.openSnippets()
	f.on("offer:on")
	f.lacks(offerOn)
	f.send(tea.PasteMsg{Content: "useful"})
	f.wantScreen("echo useful")
}
