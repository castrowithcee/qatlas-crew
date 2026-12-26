package doctor

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
)

// AreaTitles are the headings of the areas.
var AreaTitles = map[string]string{
	AreaVersion: "Version", AreaSettings: "Settings", AreaTerminal: "Terminal", AreaTools: "Tools",
	AreaMachines: "Other machines",
}

// StateWord is what people read for a severity.
func StateWord(s kit.Severity) string {
	if s == kit.SeverityUnchecked {
		return "not checked"
	}
	return string(s)
}

// Tally counts what is left to look at.
func Tally(r kit.Report) string {
	count := map[kit.Severity]int{}
	for _, f := range r.Findings {
		count[f.Severity]++
	}
	return fmt.Sprintf("%s, %s, %d not checked.", counted(count[kit.SeverityError], "error"),
		counted(count[kit.SeverityWarning], "warning"), count[kit.SeverityUnchecked])
}

func counted(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return strconv.Itoa(n) + " " + what + "s"
}

// NextStep splits the next step of a finding into its text and the commands that stand on lines of their own.
func NextStep(f kit.Finding) (text string, commands []string) {
	if list, ok := strings.CutPrefix(f.NextStep, "Run: "); ok {
		return "Run:", strings.Split(list, "; ")
	}
	return f.NextStep, nil
}

// Repairable are the findings of r that Repair can work on. The servers come last, because replacing one can end
// the window that asked for it.
func Repairable(r kit.Report) []kit.Finding {
	out := slices.DeleteFunc(slices.Clone(r.Findings), func(f kit.Finding) bool {
		return f.Repair == nil || f.Repair.NeedsRoot
	})
	slices.SortStableFunc(out, func(a, b kit.Finding) int {
		switch last := a.Check == serverCheck; {
		case last == (b.Check == serverCheck):
			return 0
		case last:
			return 1
		}
		return -1
	})
	return out
}

// Repair repairs each finding and returns why those failed that did, by finding ID. Only call it with a yes.
func Repair(ctx context.Context, findings []kit.Finding) map[string]error {
	failed := map[string]error{}
	for _, f := range findings {
		func() {
			defer func() {
				if p := recover(); p != nil {
					failed[f.ID] = fmt.Errorf("repair panicked: %v", p)
				}
			}()
			if err := f.Repair.Run(ctx); err != nil {
				failed[f.ID] = err
			}
		}()
	}
	return failed
}

// Outcomes says for each repaired finding how it went. failed is that of Repair, and after the report since then.
func Outcomes(findings []kit.Finding, failed map[string]error, after kit.Report) (out []string) {
	for _, f := range findings {
		text := "Repaired: " + f.Repair.Summary
		if err := failed[f.ID]; err != nil {
			text = "Failed: " + f.Repair.Summary + ": " + err.Error()
		} else if now, ok := after.Find(f.ID); ok && now.Severity != kit.SeverityOK {
			text = "Ran, but still not ok: " + f.Repair.Summary
		}
		out = append(out, text)
	}
	return out
}
