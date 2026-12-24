package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

var errOwnInterface = errors.New("this describes the interface of this qcrew, leave out --machine")

// methodInfo is a method as "qcrew api" shows it.
type methodInfo struct {
	Name    string         `json:"name"`
	Summary string         `json:"summary"`
	View    api.ViewNeed   `json:"view,omitempty"`
	Command string         `json:"command,omitempty"`
	Args    map[string]any `json:"args,omitempty"`
	Result  map[string]any `json:"result,omitempty"`
}

func (c *control) apiCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use: "api", Short: "Describe the interface of the server and read the session", Args: cobra.NoArgs,
		Long:    "Without a subcommand it prints the methods of the server with their JSON Schemas.",
		Example: "  qcrew api",
		RunE: func(*cobra.Command, []string) error {
			if c.machine != "" {
				return errOwnInterface
			}
			var out []methodInfo
			for _, m := range api.Methods {
				info := methodInfo{Name: m.Name, Summary: m.Summary, View: m.View,
					Args: api.Schema(m.Args), Result: api.Schema(m.Result)}
				if m.Command != nil {
					info.Command = "qcrew " + m.Command.Path
				}
				out = append(out, info)
			}
			return c.writeIndented(out)
		},
	}
	cmd.AddCommand(c.schemaCommand(), c.snapshotCommand())
	return cmd
}

func (c *control) writeIndented(v any) error {
	enc := json.NewEncoder(c.stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// schemaCommand prints or writes the published schema. It needs no session.
// The file flag is not --output, which names the format of every command.
func (c *control) schemaCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use: "schema", Short: "Print the schema of the whole interface", Args: cobra.NoArgs,
		Example: "  qcrew api schema --file qcrew-api.schema.json",
	}
	full := cmd.Flags().Bool("json", false, "print the whole schema")
	file := cmd.Flags().String("file", "", "write the whole schema to this file")
	cmd.MarkFlagsMutuallyExclusive("json", "file")
	cmd.RunE = func(*cobra.Command, []string) error {
		if c.machine != "" {
			return errOwnInterface
		}
		d := api.NewDocument()
		if !*full && *file == "" {
			_, err := fmt.Fprintf(c.stdout, "%s\nschema_version: %d\nprotocol: %d (oldest accepted %d)\n"+
				"methods: %d\nevents: %d\nerrors: %d\n\n"+
				"Use `qcrew api schema --json` to print the full schema.\n"+
				"Use `qcrew api schema --file PATH` to write it to a file.\n",
				d.Title, d.SchemaVersion, d.Protocol.Version, d.Protocol.MinVersion,
				len(d.Methods), len(d.Events), len(d.Errors))
			return err
		}
		b, err := d.Encode()
		if err != nil {
			return err
		}
		if *file != "" {
			return replaceFile(*file, b)
		}
		_, err = c.stdout.Write(b)
		return err
	}
	return cmd
}

// replaceFile writes data to path, which after a failure is as it was before.
func replaceFile(path string, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".qcrew-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Chmod(0o644); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// snapshotCommand prints what state.get returns: it only reads.
func (c *control) snapshotCommand() *cobra.Command {
	return &cobra.Command{
		Use: "snapshot", Short: "Print the current state of the session as JSON", Args: cobra.NoArgs,
		Example: "  qcrew api snapshot",
		RunE: func(*cobra.Command, []string) error {
			l, err := c.open()
			if err != nil {
				return err
			}
			defer l.close()
			var raw json.RawMessage
			if err := l.call(api.MethodStateGet, nil, &raw); err != nil {
				return err
			}
			var out bytes.Buffer
			if err := json.Indent(&out, raw, "", "  "); err != nil {
				return err
			}
			out.WriteByte('\n')
			_, err = c.stdout.Write(out.Bytes())
			return err
		},
	}
}
