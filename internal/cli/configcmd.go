// "config check" and "config reset-keys" follow herdr (src/cli.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package cli

import (
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

var errSettings = errors.New("the settings file has problems")

// configCommands adds the commands on the settings file that need no server.
func (c *control) configCommands(parent *cobra.Command) {
	add := func(use, short string, run func() error) {
		parent.AddCommand(&cobra.Command{Use: use, Short: short, Example: "  qcrew config " + use, Args: cobra.NoArgs,
			RunE: func(*cobra.Command, []string) error {
				if err := c.hereOnly(); err != nil {
					return err
				}
				return run()
			}})
	}
	add("check", "Check the settings file", c.configCheck)
	add("reset-keys", "Back up the settings file and remove the own key bindings", c.configResetKeys)
	add("defaults", "Print a settings file with all defaults", c.configDefaults)
}

func (c *control) configReload(m api.Method, cmd *cobra.Command) {
	cmd.Args = cobra.NoArgs
	cmd.RunE = func(*cobra.Command, []string) error {
		return c.withAgent(func(l *link) error {
			var res api.ConfigReloaded
			if err := l.call(m.Name, nil, &res); err != nil {
				return err
			}
			return c.writeProblems(res.Problems)
		})
	}
}

func (c *control) configCheck() error {
	layout, err := store.Home()
	if err != nil {
		return err
	}
	return c.writeProblems(config.Check(layout.ConfigFile()))
}

// writeProblems writes what is wrong in the settings file and fails if anything
// is.
func (c *control) writeProblems(problems []string) error {
	if c.program.Format() == output.FormatJSON {
		if err := writeJSON(c.stdout, api.ConfigReloaded{Problems: problems}); err != nil {
			return err
		}
	} else if len(problems) == 0 {
		fmt.Fprintln(c.stdout, "config: ok")
	} else {
		fmt.Fprintln(c.stdout, "config: issues found")
		for _, p := range problems {
			fmt.Fprintln(c.stdout, visible(p, ""))
		}
	}
	if len(problems) > 0 {
		return errSettings
	}
	return nil
}

func (c *control) configResetKeys() error {
	layout, err := store.Home()
	if err != nil {
		return err
	}
	path := layout.ConfigFile()
	backup, err := config.ReadFile(path).ResetKeys()
	if err != nil {
		return errors.New(visible(err.Error(), ""))
	}
	if backup == "" {
		fmt.Fprintf(c.stdout, "No own key bindings in %s. The default keys apply already.\n", visible(path, ""))
		return nil
	}
	fmt.Fprintf(c.stdout, "Created backup: %s\nRemoved \"keys\" and \"commands\" from %s.\n"+
		"A running session takes the default keys after 'qcrew config reload' or 'Reload config'.\n",
		visible(backup, ""), visible(path, ""))
	return nil
}

func (c *control) configDefaults() error {
	data, err := config.DefaultDocument()
	if err != nil {
		return err
	}
	_, err = c.stdout.Write(data)
	return err
}
