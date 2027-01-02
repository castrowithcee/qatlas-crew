package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/favorites"
	manager "github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/desktop"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/remote/setup"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/files"
	"github.com/castrowithcee/qatlas-crew/internal/ui/git"
	"github.com/castrowithcee/qatlas-crew/internal/ui/overview"
)

const (
	// envInPane is "1" for the programs in a pane.
	envInPane = "QCREW"
	// endTimeout is how long a server may take from closing a connection to
	// its end.
	endTimeout  = 3 * time.Second
	endInterval = 50 * time.Millisecond
)

// attach shows a session in the terminal of this process, and starts it if it
// does not run. A client that is asked to update leaves for it, and comes back
// with this program if the update fails.
func attach(s *session.Session, stdout io.Writer) error {
	done, note, err := updateAtStart(s, []string{"session", "attach", s.Name()}, stdout)
	if done {
		return err
	}
	return attachTo(s, nil, note, stdout)
}

// attachTo is attach, or with f shows the session on another machine, for which
// s only names the settings here. note is what the window has to say about the start, "" for nothing.
func attachTo(s *session.Session, f *far, note string, stdout io.Writer) error {
	if err := refuseNested(s); err != nil {
		return err
	}
	name, args := s.Name(), []string{"session", "attach", s.Name()}
	if f != nil {
		name, args = f.session, f.arguments()
	}
	for {
		version, next, err := showSession(s, f, note, stdout)
		note = ""
		if next != "" && err == nil {
			if s, err = switchSession(next); err != nil {
				return err
			}
			name, args = s.Name(), []string{"session", "attach", s.Name()}
			continue
		}
		if errors.Is(err, ui.ErrHandover) {
			return openAgain(s, f, args, stdout)
		}
		if version == "" || err != nil {
			return err
		}
		if again, err := updateClient(name, args, version, stdout); !again {
			return err
		}
	}
}

// refuseNested keeps qcrew from opening a session in one of its own panes. As
// in herdr, a setting allows it.
func refuseNested(s *session.Session) error {
	if os.Getenv(envInPane) != "1" {
		return nil
	}
	if settings, _, err := config.Open(s.ConfigFile()); err == nil && settings.Config().AllowNested {
		return nil
	}
	return errors.New("this terminal is a pane of qcrew, and a session is not opened inside another unless " +
		"config.yaml has \"allow_nested: true\"")
}

// switchSession is the session next that the user has chosen in the window of another one.
func switchSession(next string) (*session.Session, error) {
	layout, err := store.Home()
	if err != nil {
		return nil, err
	}
	return session.Open(layout, next)
}

// showSession returns the version the user wants to update to, or the session to open instead, each "" if the
// client ended for another reason.
func showSession(s *session.Session, f *far, note string, stdout io.Writer) (version, next string, err error) {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return "", "", errors.New("a session can only be opened in a terminal, but input or output is redirected")
	}
	width, height, err := term.GetSize(os.Stdout.Fd())
	if err != nil {
		return "", "", fmt.Errorf("the size of the terminal is unknown: %w", err)
	}
	dir, env := surroundings(f)
	side, layout, err := sidebarFor(s, f, stdout)
	if err != nil {
		return "", "", err
	}
	side.NotRenewed = note // a server that stays old says so instead
	conn, err := open(s, f, side, stdout)
	if err != nil {
		return "", "", err
	}
	room := ui.PaneRoom(width, height, side)
	c, err := client.Attach(conn, room, dir, env...)
	if err != nil {
		return "", "", err
	}
	model, leave := surface(c, f, side, manager.Options{Layout: layout, Dial: dialer(s, layout, side),
		DialExtra: extraDialer(s, layout), Own: c, Size: room, Dir: dir, Env: env})
	w := startWatchdog()
	err = ui.Run(model)
	w.stop()
	ended := leave() // may take a while, so the terminal is as before by then
	version, next, err = sayEnd(s, f, side, ended, err, stdout)
	sayKept(side.Prompts, stdout)
	return version, next, heldBack(err, f, side.Prompts, stdout)
}

// sidebarFor is the sidebar of the session s with all that the client is started with.
func sidebarFor(s *session.Session, f *far, stdout io.Writer) (*ui.Sidebar, store.Layout, error) {
	side, err := loadSidebar(s, f)
	if err != nil {
		fmt.Fprintf(stdout, "The sidebar has its default looks: %v\n", err)
	}
	settings := readSettings(s, side, stdout)
	side.ConfigFile, side.Session = s.ConfigFile(), shownSession(s, f)
	// Without a home folder the window says that there is no folder.
	side.SnippetsDir, _ = store.SnippetsDir()
	layout, err := store.Home()
	if err != nil {
		return nil, layout, err
	}
	side.Updates = updates(layout, settings)
	side.Doctor, side.Renewals = doctorDeps, &ui.Renewals{}
	side.Setup = &ui.Setup{Layout: layout, Wanted: setup.Wanted, SSHConfig: remote.DefaultSSHConfig(), AutoUpdates: autoUpdates(settings),
		Host: func(to, file string) ui.SetupHost { return telling(sshTo(layout, to, file), side.Renewals) }}
	side.Here = here()
	side.Favorites = favoritesFor(layout, f)
	if layout.Unused() { // before the server saves its session there
		side.Welcome = layout.Greet
	}
	if f == nil {
		side.Sessions = sessionControl(layout, s.Name())
	}
	return side, layout, nil
}

// favoritesFor is where the favorites are and how their machines are matched, nothing without a home folder.
func favoritesFor(layout store.Layout, f *far) ui.Favorites {
	file, err := store.FavoritesFile()
	if err != nil {
		return ui.Favorites{}
	}
	out := ui.Favorites{File: file, Resolve: func(ctx context.Context, to, config string) (remote.Endpoint, error) {
		return sshTo(layout, to, config).Resolve(ctx)
	}}
	if f != nil {
		out.Far = favorites.Machine{Target: f.ssh.Target, Config: f.ssh.Config}
	}
	return out
}

// sayEnd says why the session is no longer on the screen, after ui.Run has ended with err. ended is that the server
// here has.
func sayEnd(s *session.Session, f *far, side *ui.Sidebar, ended bool, err error,
	stdout io.Writer) (version, next string, _ error) {
	stopped := false
	if err == nil {
		version = side.Updates.Chosen
		if side.Sessions != nil {
			next, stopped = side.Sessions.Next, side.Sessions.Stopped
		}
	}
	switch {
	case next != "": // the next session takes over the screen
	case stopped:
		fmt.Fprintf(stdout, "Session %q has stopped.\n", s.Name())
	case version != "", errors.Is(err, ui.ErrHandover):
	case err == nil && ended:
		fmt.Fprintf(stdout, "Detached. The server of session %q has ended before.\n", s.Name())
	case f != nil:
		err = f.farewell(err, stdout)
	default:
		err = farewell(s, err, stdout)
	}
	return version, next, err
}

// shownSession is the name of the session that shows, here or with f elsewhere.
func shownSession(s *session.Session, f *far) string {
	if f != nil {
		return f.session
	}
	return s.Name()
}

// here is this machine as far as the user interface takes files from it. The user sits at another one if they came
// through SSH, and maybe if there is no desktop.
func here() *ui.Here {
	out := &ui.Here{}
	if desktop.Far() || !desktop.Shown() {
		if out.Name, _ = os.Hostname(); out.Name == "" {
			out.Name = "this server"
		}
	}
	if desktop.Shown() {
		out.Show = desktop.Reveal
	}
	if desktop.HasDialog() {
		out.Dialog = desktop.Choose
	}
	return out
}

// surface is the user interface for c, and how to leave its sessions, which tells
// whether the server here has ended. Beside the session here it shows all saved
// machines, that of --remote stands alone.
func surface(c *client.Client, f *far, side *ui.Sidebar, o manager.Options) (m *ui.Model, leave func() bool) {
	side.SnippetSync = true
	areas := func(c *client.Client, t *state.Tab) ui.Area {
		switch t.Kind {
		case state.KindOverview:
			return overview.New(c, side)
		case state.KindFiles:
			list := files.New(c)
			list.Switches = side.FileSwitches
			list.Markdown = side
			return list
		case state.KindFile:
			file := files.NewFile(c, t.Dir, t.Path)
			file.Markdown = side
			return file
		case state.KindGit:
			return git.New(c)
		case state.KindDiff:
			return git.NewDiff(c)
		}
		return nil
	}
	if f != nil {
		side.Extra = f.extra
		return ui.NewModel(c, o.Size, side, areas), func() bool { c.Close(); return false }
	}
	all := manager.New(o)
	return ui.NewMachines(all, o.Size, side, areas), func() bool {
		own := all.Machines()[0]
		all.Close()
		return own.State != manager.Connected
	}
}

// surroundings are the directory and the environment of this process. They mean
// nothing to a server elsewhere.
func surroundings(f *far) (dir string, env []api.ClientEnv) {
	if f != nil {
		return "", nil
	}
	dir, err := os.Getwd()
	if err != nil {
		dir = "" // the directory is gone, the server has one of its own
	}
	return dir, []api.ClientEnv{{SSHAuthSock: os.Getenv("SSH_AUTH_SOCK"), Display: os.Getenv("DISPLAY"),
		WaylandDisplay: os.Getenv("WAYLAND_DISPLAY")}}
}

func loadSidebar(s *session.Session, f *far) (*ui.Sidebar, error) {
	if f != nil {
		return f.sidebar()
	}
	return ui.LoadSidebar(s.ClientFile())
}

// clientCapabilities are what this client understands, of a server here and elsewhere.
var clientCapabilities = []string{proto.CapScreenDelta, proto.CapPixelMouse, proto.CapAllKeys, proto.CapScreenLinks,
	proto.CapFilesSudo,
	proto.CapFilesArchive,
	proto.CapFilesText,
	proto.CapFilesPermissions,
	proto.CapFilesSecurity,
	proto.CapFilesCopy,
	proto.CapScreenImages, proto.CapScreenMatches, proto.CapCursorDefault, proto.CapNotify, proto.CapBackground,
	proto.CapPasteGuard, proto.CapPasteAtPrompt, proto.CapPasteImage, proto.CapHandover, proto.CapTransfer, proto.CapFileSums, proto.CapFilesReadable,
	proto.CapPaneInset, proto.CapPaneInsetRows, proto.CapScripts, proto.CapTabKinds, proto.CapTabMirrors, proto.CapTabDiffs,
	proto.CapFilesUndo, proto.CapFilesTrash, proto.CapFilesUsage, proto.CapFilesSearches, proto.CapFilesRenameMany,
	proto.CapFilesSearch,
	proto.CapGitBlame,
	proto.CapGitClone,
	proto.CapGitClones,
	proto.CapGitCompare,
	proto.CapLargeFiles,
	proto.CapLargeLimits,
	proto.CapLargeTell,
	proto.CapPanePaths}

// open connects to the server of the session, here or with f elsewhere.
func open(s *session.Session, f *far, side *ui.Sidebar, stdout io.Writer) (*proto.Conn, error) {
	if f == nil {
		return openHere(s, side, stdout)
	}
	if err := f.adjust(side, stdout); err != nil {
		return nil, err
	}
	f.ssh = telling(f.ssh, side.Renewals)
	return f.connect(stdout)
}

// sayKept says where the texts of prompts are that were still open at the end.
func sayKept(p *ui.Prompts, stdout io.Writer) {
	for _, file := range p.Kept {
		fmt.Fprintf(stdout, "Your unsaved prompt text is kept in %s\n", file)
	}
	if p.Lost != nil {
		fmt.Fprintf(stdout, "Your unsaved prompt text could not be kept: %v\n", p.Lost)
	}
}

// heldBack keeps a session elsewhere from opening by itself on another server while that would hide where texts were
// kept. The one here only gets there without any open prompt.
func heldBack(err error, f *far, p *ui.Prompts, stdout io.Writer) error {
	if f == nil || !errors.Is(err, ui.ErrHandover) || len(p.Kept) == 0 && p.Lost == nil {
		return err
	}
	fmt.Fprintln(stdout, "Another server has taken over the session. Run qcrew again to open it.")
	return nil
}

// farewell says why the session is no longer on the screen.
func farewell(s *session.Session, err error, stdout io.Writer) error {
	switch {
	case err == nil:
		fmt.Fprintf(stdout, "Detached. Session %q keeps running.\n", s.Name())
	case errors.Is(err, ui.ErrNoSpace):
		fmt.Fprintf(stdout, "The last space of session %q was closed.\n", s.Name())
	case !errors.Is(err, client.ErrClosed):
		return err
	case stopped(s) && s.HoldsPrograms():
		return fmt.Errorf("the server of session %q has ended, but its programs go on. Attach again, its log is %s", s.Name(), s.LogFile())
	case stopped(s):
		fmt.Fprintf(stdout, "Session %q has stopped. Its log is %s.\n", s.Name(), s.LogFile())
	default:
		return fmt.Errorf("%w. Session %q still runs, attach again", err, s.Name())
	}
	return nil
}

// stopped waits a moment for the end of a server that closed the connection.
func stopped(s *session.Session) bool {
	for end := time.Now().Add(endTimeout); time.Now().Before(end); time.Sleep(endInterval) {
		conn, err := s.Connect()
		if err == nil {
			_ = conn.Close()
			return false
		}
		if errors.Is(err, session.ErrNotRunning) || errors.Is(err, session.ErrUnknown) {
			return true
		}
	}
	return false
}
