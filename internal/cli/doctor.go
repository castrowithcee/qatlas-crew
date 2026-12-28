package cli

import (
	"context"
	"errors"
	"os"
	"slices"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/doctor"
)

// doctorDeps is a test seam.
var doctorDeps = doctor.Local

const doctorLong = `Check the versions, the settings, the terminal, the tools and the saved machines.

Each finding says what is wrong and what to do next. At a terminal doctor then lists what it can repair
and asks once. Without a terminal it only reports. --confirm repairs without a question. Nothing is
repaired on other machines. Naming findings by their ID limits the report and the repairs to them.

It ends with exit code 3 if an error remains.`

func (c *control) doctorCommand() (*cobra.Command, error) {
	cmd := &cobra.Command{
		Use: "doctor [FINDING...]", Short: "Check the setup and repair what is safe", Long: doctorLong,
		Example: "  qcrew doctor\n  qcrew doctor --confirm\n  qcrew doctor --output json",
	}
	// A failure here must only fail doctor, not every command of the tree.
	d, failed := doctorDeps()
	blanket := false
	d.NamedOnly = func() bool { return blanket }
	var reg *kit.Registry
	if failed == nil {
		d.Terminal = c.doctorTerminal(d)
		reg, failed = doctor.New(d)
	}
	if failed != nil {
		reg = kit.New(kit.Options{})
	}
	if err := kit.Attach(cmd, c.program, reg, kit.CommandOptions{}); err != nil {
		return nil, err
	}
	run := cmd.RunE
	// The gate of the kit is its own. This one only asks, --confirm is read from the command.
	table := &doctorTable{c: c, reg: reg, paths: []string{printable(d.Layout.Root), printable(d.Program)},
		gate: c.program.AddGate(&cobra.Command{}, cobracli.Gates{Change: true})}
	table.paths = slices.DeleteFunc(table.paths, func(p string) bool { return p == "" })
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := c.hereOnly(); err != nil {
			return err
		}
		if failed != nil {
			return failed
		}
		confirmed, err := cmd.Flags().GetBool("confirm")
		if err != nil {
			return err
		}
		blanket = confirmed && len(args) == 0
		if c.program.Format() == output.FormatTable && !c.program.Agent() {
			return table.run(cmd, args)
		}
		return run(cmd, args)
	}
	return cmd, nil
}

// doctorTerminal asks the terminal of this run, nil if there is none. A run for a machine leaves it alone.
func (c *control) doctorTerminal(d doctor.Deps) func(context.Context) (doctor.TerminalFacts, error) {
	in, isFileIn := c.stdin.(*os.File)
	out, isFileOut := c.stdout.(*os.File)
	if !isFileIn || !isFileOut || !term.IsTerminal(in.Fd()) || !term.IsTerminal(out.Fd()) {
		return nil
	}
	probe := doctor.ProbeTerminal(in, out, d.Environ)
	return func(ctx context.Context) (doctor.TerminalFacts, error) {
		// The format is only known once the flags are parsed.
		if c.program.Agent() || c.program.Format() != output.FormatTable {
			return doctor.TerminalFacts{}, errors.New("machine-readable output")
		}
		return probe(ctx)
	}
}
