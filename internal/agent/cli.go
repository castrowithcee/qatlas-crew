package agent

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const explainUsage = `usage: qcrew agent explain [flags] <agent>

Reads a screen from stdin, or from -file, and shows which detection rule
decided the state of the agent.

flags:
`

// RunCLI runs "qcrew agent <args>". Rule files in overrideDir win over the
// downloaded ones in cacheDir and the bundled ones. It returns the exit code.
func RunCLI(args []string, stdin io.Reader, stdout, stderr io.Writer, overrideDir, cacheDir string) int {
	if len(args) == 0 || args[0] != "explain" {
		fmt.Fprintln(stderr, "usage: qcrew agent explain [flags] <agent>")
		return 2
	}
	fs := flag.NewFlagSet("qcrew agent explain", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, explainUsage)
		fs.PrintDefaults()
	}
	file := fs.String("file", "", "read the screen from this file instead of stdin")
	title := fs.String("title", "", "terminal title (OSC) to test the osc_title regions")
	progress := fs.String("progress", "", "progress text (OSC) to test the osc_progress regions")
	all := fs.Bool("all", false, "list every rule, not only the winner")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	screen, err := readScreen(*file, stdin)
	if err != nil {
		fmt.Fprintln(stderr, "qcrew:", err)
		return 1
	}
	cat, err := Load(overrideDir)
	if err != nil {
		fmt.Fprintln(stderr, "qcrew:", err)
		return 1
	}
	cat.UseCache(cacheDir)
	l, ok := cat.Lookup(fs.Arg(0))
	if !ok {
		fmt.Fprintf(stderr, "qcrew: unknown agent %q, known: %s\n", fs.Arg(0), strings.Join(cat.IDs(), ", "))
		return 1
	}
	printExplain(stdout, l.Explain(Input{Screen: screen, OSCTitle: *title, OSCProgress: *progress}), *all)
	return 0
}

func readScreen(file string, stdin io.Reader) (string, error) {
	var data []byte
	var err error
	if file != "" {
		data, err = os.ReadFile(file)
	} else {
		data, err = io.ReadAll(stdin)
	}
	return string(data), err
}

func printExplain(w io.Writer, ex Explain, all bool) {
	fmt.Fprintf(w, "agent:  %s\nstate:  %s\nrules:  %s", ex.Agent, ex.State, ex.Source.Label())
	if ex.Version != "" {
		fmt.Fprintf(w, " (version %s)", ex.Version)
	}
	fmt.Fprintln(w)
	switch {
	case ex.Matched != nil:
		fmt.Fprintf(w, "rule:   %s (priority %d, region %s)\n", ex.Matched.ID, ex.Matched.Priority, ex.Matched.Region)
	default:
		fmt.Fprintf(w, "rule:   none (%s)\n", ex.FallbackReason)
	}
	if ex.SkippedUpdateReason != "" {
		fmt.Fprintf(w, "skip:   state update skipped (%s)\n", ex.SkippedUpdateReason)
	}
	if ex.Warning != "" {
		fmt.Fprintf(w, "warning: %s\n", ex.Warning)
	}
	if !all {
		return
	}
	for _, r := range ex.Evaluated {
		mark := "no "
		if r.Matched {
			mark = "yes"
		}
		fmt.Fprintf(w, "  %s %-34s %-9s priority %-5d region %s\n", mark, r.ID, r.State, r.Priority, r.Region)
	}
}
