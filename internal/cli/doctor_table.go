package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/doctor"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
)

// doctorTable is "qcrew doctor" for people: the report of the kit is one table row per finding, far too wide
// to read. It behaves as the command of the kit does, which the other formats keep.
type doctorTable struct {
	c     *control
	reg   *kit.Registry
	gate  *cobracli.Gate
	paths []string // never broken across lines, also with spaces
}

// stateWidth is the column of the state words, the longest is "warning" or "unknown".
const stateWidth = 9

func (t *doctorTable) run(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	report, err := t.report(ctx, args)
	if err != nil {
		return err
	}
	confirmed, err := cmd.Flags().GetBool("confirm")
	if err != nil {
		return err
	}
	ask := !confirmed && onTerminal(t.c.stdin) && onTerminal(t.c.stdout) && onTerminal(t.c.stderr)
	if ask {
		t.write(cmd.OutOrStdout(), report)
	}
	ran := false
	if confirmed || ask {
		if report, ran, err = t.repair(ctx, cmd, args, report, confirmed); err != nil {
			return err
		}
	}
	if !ask || ran {
		t.write(cmd.OutOrStdout(), report)
	}
	if !report.HasError() {
		return nil
	}
	exit, err := cobracli.NewExit(kit.DefaultErrorExit, nil)
	if err != nil {
		return err
	}
	return exit
}

// repair runs the repairs of report if they may, and returns the report that is true afterwards and whether
// anything ran.
func (t *doctorTable) repair(ctx context.Context, cmd *cobra.Command, args []string, report kit.Report,
	confirmed bool) (kit.Report, bool, error) {
	repairs := doctor.Repairable(report)
	if len(repairs) == 0 {
		return report, false, nil
	}
	if ok, err := t.plan(cmd.ErrOrStderr(), repairs, confirmed); err != nil || !ok {
		return report, false, err
	}
	failed := doctor.Repair(ctx, repairs)
	after, err := t.report(ctx, args)
	if err != nil {
		return report, false, err
	}
	for _, text := range doctor.Outcomes(repairs, failed, after) {
		t.lines(cmd.ErrOrStderr(), "", "  ", printable(text), t.width())
	}
	fmt.Fprintln(cmd.OutOrStdout())
	return after, true, nil
}

// report runs the checks and keeps the findings named by ids, or all. A named finding that is gone is stood
// in for by the finding of its check.
func (t *doctorTable) report(ctx context.Context, ids []string) (kit.Report, error) {
	full, err := t.reg.Run(ctx)
	if err != nil || len(ids) == 0 {
		return full, err
	}
	want := map[string]bool{}
	for _, id := range ids {
		if _, ok := full.Find(id); !ok {
			check, _, _ := strings.Cut(id, ".")
			if _, ok := full.Find(check); !ok {
				return full, unknownDoctorFinding(full, id)
			}
			id = check
		}
		want[id] = true
	}
	full.Findings = slices.DeleteFunc(full.Findings, func(f kit.Finding) bool { return !want[f.ID] })
	return full, nil
}

func unknownDoctorFinding(r kit.Report, id string) error {
	var names []string
	for _, f := range r.Findings {
		names = append(names, f.ID)
	}
	return &cli.Failure{
		Code: output.CodeUsage, Usage: true, Message: fmt.Sprintf("%q is not a finding", id),
		NextStep: "Choose from: " + strings.Join(names, ", ") + ".",
	}
}

// plan lists the repairs and asks once unless confirmed is set. It reports whether they may run.
func (t *doctorTable) plan(w io.Writer, repairs []kit.Finding, confirmed bool) (bool, error) {
	width := t.width()
	fmt.Fprintln(w, "\nRepairs:")
	names := make([]string, len(repairs))
	for i, f := range repairs {
		names[i] = printable(f.Repair.Summary)
		t.lines(w, "  - ", "    ", names[i], width)
		for _, step := range f.Repair.Display {
			fmt.Fprintln(w, "      "+printable(step)) // a command stays whole
		}
	}
	if confirmed {
		return true, nil
	}
	// Room is left for the "[y/N]" that the gate adds.
	question := strings.Join(t.wrap("Make these repairs now: "+strings.Join(names, "; ")+"?", width-7), "\n")
	// Late answers of the terminal to the checks must not count as the answer.
	flushInput(t.c.stdin.(*os.File))
	err := t.gate.Run(cobracli.Request{Question: question, Changes: true}, func() error { return nil })
	var failure *cli.Failure
	if errors.As(err, &failure) && failure.Code == output.CodeConfirmationDeclined {
		fmt.Fprintln(w, "Nothing was changed.")
		return false, nil
	}
	return err == nil, err
}

// write draws the report, by area, and counts what is left to look at.
func (t *doctorTable) write(w io.Writer, report kit.Report) {
	width, area := t.width(), ""
	for _, f := range report.Findings {
		if f.Area != area {
			if area != "" {
				fmt.Fprintln(w)
			}
			area = f.Area
			fmt.Fprintln(w, doctor.AreaTitles[area])
		}
		t.finding(w, f, width)
	}
	fmt.Fprintf(w, "\n%s\n", doctor.Tally(report))
}

func (t *doctorTable) finding(w io.Writer, f kit.Finding, width int) {
	subject := f.Subject
	if f.Repair != nil || f.Severity == kit.SeverityError || f.Severity == kit.SeverityWarning {
		subject += "  [" + f.ID + "]"
	}
	indent := strings.Repeat(" ", stateWidth+2)
	t.lines(w, fmt.Sprintf("  %-*s", stateWidth, doctor.StateWord(f.Severity)), indent, printable(subject), width)
	for _, text := range []string{f.Cause, f.Reason} {
		if text != "" {
			t.lines(w, indent, indent, printable(text), width)
		}
	}
	if next, commands := doctor.NextStep(f); next != "" {
		t.lines(w, indent, indent, printable(next), width)
		for _, command := range commands {
			fmt.Fprintln(w, indent+printable(command))
		}
	}
}

// lines writes text wrapped to width, the first line after first and the others after rest.
func (t *doctorTable) lines(w io.Writer, first, rest, text string, width int) {
	for i, line := range t.wrap(text, width-len(first)) {
		if i > 0 {
			first = rest
		}
		fmt.Fprintln(w, first+line)
	}
}

// word is what a line must not be broken in: a quoted command, or a run without spaces.
var word = regexp.MustCompile(`'[^']+'[^\s']*|\S+`)

// wrap breaks text into lines of width. What is wider by itself gets a line of its own.
func (t *doctorTable) wrap(text string, width int) []string {
	for _, path := range t.paths {
		text = strings.ReplaceAll(text, path, strings.ReplaceAll(path, " ", "\x00"))
	}
	var out []string
	line := ""
	for _, w := range word.FindAllString(text, -1) {
		switch {
		case line == "":
			line = w
		case ansi.StringWidth(line)+1+ansi.StringWidth(w) <= width:
			line += " " + w
		default:
			out, line = append(out, line), w
		}
	}
	out = append(out, line)
	for i := range out {
		out[i] = strings.ReplaceAll(out[i], "\x00", " ")
	}
	return out
}

// width is that of the terminal the report goes to, 80 without one.
func (t *doctorTable) width() int {
	if f, ok := t.c.stdout.(*os.File); ok {
		if w, _, err := term.GetSize(f.Fd()); err == nil && w > 0 {
			return max(w, 40)
		}
	}
	return 80
}

func onTerminal(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && term.IsTerminal(f.Fd())
}

func printable(s string) string { return notify.Clean(s, 4000) }
