package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/release"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const updateLong = `Install the newest release of qcrew in place of this one, after a question. It is a stable one, or
with "update_channel: preview" in config.yaml also a release candidate, the newer of both.

The signature and the checksum of the release are checked before anything changes. If the update fails, this version
stays. Afterwards the servers of the running sessions are replaced as with "qcrew session restart", so the programs in
them go on, and open windows come back by themselves. An update can also be started inside a pane.`

// update is one run of "qcrew update".
type update struct {
	stdout, stderr io.Writer
	program        *cobracli.Program
	gate           *cobracli.Gate
	check          bool
}

// RunUpdate runs "qcrew update <args>" and returns the exit code.
func RunUpdate(args []string, stdout, stderr io.Writer) int {
	u := &update{stdout: stdout, stderr: stderr}
	root := &cobra.Command{Use: "qcrew", Short: "agentic work in the terminal"}
	p, err := cobracli.New(root, cobracli.Options{Version: strings.ReplaceAll(buildinfo.Version, " ", "-")})
	if err != nil {
		return fail(stderr, err)
	}
	u.program = p
	root.AddCommand(u.command())
	return p.Execute(append([]string{"update"}, args...), stdout, stderr)
}

// command is "qcrew update" as a command of u.program.
func (u *update) command() *cobra.Command {
	cmd := &cobra.Command{
		Use: "update", Short: "Install the newest release, running programs go on", Long: updateLong, Args: cobra.NoArgs,
		Example: "  qcrew update\n  qcrew update --check --output json",
		RunE:    func(cmd *cobra.Command, _ []string) error { return u.run(cmd.Context()) },
	}
	cmd.Flags().BoolVar(&u.check, "check", false, "only show whether there is a newer version")
	u.gate = u.program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func (u *update) run(ctx context.Context) error {
	release.CleanUp()
	up, err := release.New()
	if err != nil {
		return err
	}
	layout, err := store.Home()
	if err != nil {
		return err
	}
	up.Preview(config.ReadFile(layout.ConfigFile()).Config.PreviewChannel())
	latest, newer, err := up.Check(ctx)
	if err != nil {
		return err
	}
	if u.check || !newer {
		return u.report(latest, newer, false, nil)
	}
	if err := up.Installable(); err != nil {
		return fmt.Errorf("version %s is available, this is %s, but %w", latest, buildinfo.Version, err)
	}
	question := fmt.Sprintf("Update qcrew from %s to %s? Programs in running sessions go on.", buildinfo.Version, latest)
	return u.gate.Run(cobracli.Request{Question: question}, func() error { return u.install(ctx, up, latest) })
}

func (u *update) install(ctx context.Context, up *release.Updater, latest string) error {
	_, restarted, err := installAndRestart(ctx, up, latest, u.progress(latest))
	if err != nil {
		return err
	}
	return u.report(latest, true, true, restarted)
}

// installAndRestart installs version and restarts the running sessions. installed reports that the new program is in
// place and its data is ready, which can be so with an error.
func installAndRestart(ctx context.Context, up *release.Updater, version string,
	progress func(done, total int64)) (installed bool, restarted []string, err error) {
	// Not earlier: an interrupt has to end a question too.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	layout, err := store.Home()
	if err != nil {
		return false, nil, err
	}
	err = up.Install(ctx, version, progress)
	var unfinished *release.UnfinishedError
	if errors.As(err, &unfinished) {
		return false, nil, fmt.Errorf("version %s is installed, but its data is not ready (%w). Running sessions keep "+
			"the version before. 'qcrew session restart NAME' tries again", version, err)
	}
	if err != nil {
		return false, nil, fmt.Errorf("%w. This is still version %s", err, buildinfo.Version)
	}
	restarted, err = session.RestartRunning(layout, up.Program())
	if err != nil {
		return true, restarted, fmt.Errorf("version %s is installed. %w", version, err)
	}
	return true, restarted, nil
}

// report prints the result, in sentences unless another format is asked for.
func (u *update) report(latest string, newer, installed bool, restarted []string) error {
	if format := u.program.Format(); format != output.FormatTable {
		return output.Encode(u.stdout, format, output.Object{Fields: []output.Field{
			{Name: "running", Value: buildinfo.Version}, {Name: "latest", Value: latest},
			{Name: "newer", Value: newer}, {Name: "installed", Value: installed},
			{Name: "restarted", Value: strings.Join(restarted, " ")},
		}})
	}
	switch {
	case installed:
		fmt.Fprintf(u.stdout, "Installed qcrew %s.\n", latest)
		for _, name := range restarted {
			fmt.Fprintf(u.stdout, "Session %q restarted.\n", name)
		}
	case newer:
		fmt.Fprintf(u.stdout, "Version %s is available, this is %s. Install it with 'qcrew update'.\n", latest, buildinfo.Version)
	default:
		fmt.Fprintf(u.stdout, "This is %s, there is no newer version.\n", buildinfo.Version)
	}
	return nil
}

// progress shows in a terminal how much of the download is done, nil elsewhere.
func (u *update) progress(latest string) func(done, total int64) {
	f, ok := u.stderr.(*os.File)
	if !ok || !term.IsTerminal(f.Fd()) || u.program.Agent() {
		return nil
	}
	return downloadProgress(f, latest)
}

// downloadProgress writes to w how much of the download of version is done.
func downloadProgress(w io.Writer, version string) func(done, total int64) {
	last := int64(-1)
	return func(done, total int64) {
		if total <= 0 || done*100/total == last {
			return
		}
		last = done * 100 / total
		fmt.Fprintf(w, "\rDownloading %s: %d%%", version, last)
		if done == total {
			fmt.Fprintln(w)
		}
	}
}
