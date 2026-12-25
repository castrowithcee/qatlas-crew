package cli

import (
	"maps"
	"os"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// machineShorts describe the commands of "qcrew machine".
var machineShorts = map[string]string{
	"list":      "List the saved machines",
	"status":    "Check them without asking for anything",
	"reconnect": "Log in here in the terminal and check the machine",
	"add":       "Start qcrew on an SSH target and save it",
	"rename":    "Give a machine another name",
	"remove":    "Forget a machine",
	"enable":    "Switch a machine on",
	"disable":   "Switch a machine off",
}

// addMachineCommands adds the commands and flags about other machines, which
// RunMachine and RunRemote run, so that they are completed too.
func addMachineCommands(root *cobra.Command) {
	top := &cobra.Command{Use: "machine", Short: "List, add, check, rename, enable, disable or remove saved machines"}
	for _, name := range slices.Sorted(maps.Keys(machineCommands)) {
		spec := machineCommands[name]
		cmd := &cobra.Command{Use: name, Short: machineShorts[name], RunE: outside}
		if spec.max > 0 && name != "add" { // add takes a target of ssh
			cmd.Use += " MACHINE"
			cmd.ValidArgsFunction = firstArg(machineNames)
		}
		for _, f := range spec.flags {
			switch f {
			case "json":
				cmd.Flags().Bool(f, false, "print JSON")
			case "name":
				cmd.Flags().String(f, "", "name of the machine")
			case "session":
				cmd.Flags().String(f, "", "session on the machine")
			case "ssh-config":
				cmd.Flags().String(f, "", "ssh config file to use for the machine")
			}
		}
		top.AddCommand(cmd)
	}
	root.AddCommand(top)
	root.Flags().String("remote", "", "open a session on another machine through ssh")
	root.Flags().String("ssh-config", "", "with --remote, the ssh config file to use")
	root.Flags().String("remote-keybindings", "", "with --remote, whose keys and commands apply")
	_ = root.RegisterFlagCompletionFunc("remote-keybindings", cobra.FixedCompletions([]string{"local", "server"}, noFiles))
}

// machineNames reads the saved machines from their file, none of them is
// contacted. Another process may hold the file for longer than somebody waits.
func machineNames(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	layout, err := store.Home()
	if err != nil {
		return nil, noFiles
	}
	if _, err := os.Stat(layout.State()); err != nil {
		return nil, noFiles // reading would create the folder
	}
	read := make(chan []remote.Machine, 1)
	go func() {
		all, _ := remote.Machines(layout)
		read <- all
	}()
	var out suggestions
	select {
	case all := <-read:
		for _, m := range all {
			out.add(m.Name, m.Target)
			out.add(m.ID, m.Name)
		}
	case <-time.After(completionTimeout):
	}
	return out.list, noFiles
}
