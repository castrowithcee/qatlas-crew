// The evidence of the verbose output and the JSON form follow herdr
// (src/cli/agent.rs, src/detect/manifest.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package agent

import (
	"encoding/json"
	"fmt"
	"io"
)

// printEvidence adds what every rule looked for and saw.
func printEvidence(w io.Writer, ex Explain) {
	fmt.Fprintf(w, "visible: idle=%t blocker=%t working=%t\n", ex.VisibleIdle, ex.VisibleBlocker, ex.VisibleWorking)
	fmt.Fprintln(w, "evaluated_rules:")
	for _, r := range ex.Evaluated {
		mark := "✗"
		if r.Matched {
			mark = "✓"
		}
		fmt.Fprintf(w, "  %s %s priority=%d region=%s state=%s\n", mark, r.ID, r.Priority, r.Region, r.State)
		fmt.Fprintf(w, "    matchers: contains=%q regex=%q line_regex=%q all=%d any=%d not=%d\n",
			r.Gate.Contains, r.Gate.Regex, r.Gate.LineRegex, len(r.Gate.All), len(r.Gate.Any), len(r.Gate.Not))
		fmt.Fprintf(w, "    region: bytes=%d preview=%q\n", r.RegionBytes, r.RegionPreview)
	}
}

type ruleJSON struct {
	ID       string        `json:"id"`
	Priority int32         `json:"priority"`
	Region   string        `json:"region"`
	State    State         `json:"state"`
	Matched  *bool         `json:"matched,omitempty"`
	Evidence *evidenceJSON `json:"evidence,omitempty"`
}

type evidenceJSON struct {
	Contains      []string `json:"contains"`
	Regex         []string `json:"regex"`
	LineRegex     []string `json:"line_regex"`
	AllCount      int      `json:"all_count"`
	AnyCount      int      `json:"any_count"`
	NotCount      int      `json:"not_count"`
	RegionBytes   int      `json:"region_bytes"`
	RegionPreview string   `json:"region_preview"`
}

func writeExplainJSON(w io.Writer, ex Explain, skipped string) error {
	rules := []ruleJSON{}
	for _, r := range ex.Evaluated {
		rules = append(rules, ruleJSON{ID: r.ID, Priority: r.Priority, Region: r.Region, State: r.State,
			Matched: &r.Matched, Evidence: &evidenceJSON{
				Contains: r.Gate.Contains, Regex: r.Gate.Regex, LineRegex: r.Gate.LineRegex,
				AllCount: len(r.Gate.All), AnyCount: len(r.Gate.Any), NotCount: len(r.Gate.Not),
				RegionBytes: r.RegionBytes, RegionPreview: r.RegionPreview,
			}})
	}
	var matched *ruleJSON
	if m := ex.Matched; m != nil {
		matched = &ruleJSON{ID: m.ID, Priority: m.Priority, Region: m.Region, State: m.State}
	}
	source := ""
	if ex.Source.Kind != "" {
		source = ex.Source.Label()
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(struct {
		Agent      string     `json:"agent"`
		State      State      `json:"state"`
		Source     string     `json:"manifest_source,omitempty"`
		Version    string     `json:"manifest_version,omitempty"`
		Matched    *ruleJSON  `json:"matched_rule"`
		Idle       bool       `json:"visible_idle"`
		Blocker    bool       `json:"visible_blocker"`
		Working    bool       `json:"visible_working"`
		Skipped    bool       `json:"screen_detection_skipped"`
		SkipReason string     `json:"screen_detection_skip_reason,omitempty"`
		SkipUpdate bool       `json:"skip_state_update"`
		UpdateWhy  string     `json:"skipped_update_reason,omitempty"`
		Fallback   string     `json:"fallback_reason,omitempty"`
		Warning    string     `json:"warning,omitempty"`
		Rules      []ruleJSON `json:"evaluated_rules"`
	}{ex.Agent, ex.State, source, ex.Version, matched, ex.VisibleIdle, ex.VisibleBlocker, ex.VisibleWorking,
		skipped != "", skipped, ex.SkipStateUpdate, ex.SkippedUpdateReason, ex.FallbackReason, ex.Warning, rules})
}
