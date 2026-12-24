package agent

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// ExplainOptions say what WriteExplain looks at.
type ExplainOptions struct {
	Agent           string
	File            string // the screen, empty for stdin
	Title, Progress string // terminal title and progress text (OSC)
	All             bool   // list every rule, not only the winner
	Verbose         bool   // all, with what the rules saw
	JSON            bool
	// Live is what a running agent gives the rules, in place of a screen.
	Live *Input
	// Skipped says why the screen of a running agent does not decide. State
	// is then its status.
	Skipped string
	State   State
}

// WriteExplain writes which detection rule decides the state of the agent for
// a screen. Rule files in overrideDir win over the downloaded ones in cacheDir
// and the bundled ones.
func WriteExplain(w io.Writer, stdin io.Reader, o ExplainOptions, overrideDir, cacheDir string) error {
	ex := Explain{Agent: o.Agent, State: o.State}
	if o.Skipped == "" {
		var err error
		if ex, err = explain(stdin, o, overrideDir, cacheDir); err != nil {
			return err
		}
	}
	switch {
	case o.JSON:
		return writeExplainJSON(w, ex, o.Skipped)
	case o.Skipped != "":
		_, err := fmt.Fprintf(w, "agent:  %s\nstate:  %s\nscreen_detection_skip_reason: %s\n", ex.Agent, ex.State, o.Skipped)
		return err
	}
	printExplain(w, ex, o.All && !o.Verbose)
	if o.Verbose {
		printEvidence(w, ex)
	}
	return nil
}

func explain(stdin io.Reader, o ExplainOptions, overrideDir, cacheDir string) (Explain, error) {
	in := Input{OSCTitle: o.Title, OSCProgress: o.Progress}
	if o.Live != nil {
		in = *o.Live
	} else {
		var err error
		if in.Screen, err = readScreen(o.File, stdin); err != nil {
			return Explain{}, err
		}
	}
	cat, err := Load(overrideDir)
	if err != nil {
		return Explain{}, err
	}
	cat.UseCache(cacheDir)
	l, ok := cat.Lookup(o.Agent)
	if !ok {
		return Explain{}, fmt.Errorf("unknown agent %q, known: %s", o.Agent, strings.Join(cat.IDs(), ", "))
	}
	return l.Explain(in), nil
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
