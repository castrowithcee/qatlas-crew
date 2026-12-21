package agent

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
)

// Limits of a rule file, the same as herdr's.
const (
	maxRules           = 128
	maxGateDepth       = 8
	maxTotalGates      = 512
	maxMatchersPerGate = 32
	maxTotalMatchers   = 1024
	maxMatcherChars    = 512

	// topLinesEngine is the first engine version that knows top_non_empty_lines.
	topLinesEngine = 3
)

// State is the status a rule assigns to an agent.
type State string

// The four states of an agent.
const (
	Idle    State = "idle"
	Working State = "working"
	Blocked State = "blocked"
	Unknown State = "unknown"
)

// Manifest is one rule file. Unknown fields in the file are an error.
type Manifest struct {
	ID               string   `toml:"id"`
	Version          *string  `toml:"version"`
	MinEngineVersion *uint32  `toml:"min_engine_version"`
	UpdatedAt        *string  `toml:"updated_at"`
	Aliases          []string `toml:"aliases"`
	Rules            []Rule   `toml:"rules"`
}

// Rule matches a region of the screen and assigns a state. Its conditions
// are the same as those of a Gate.
type Rule struct {
	ID              string  `toml:"id"`
	State           *State  `toml:"state"`
	Priority        int32   `toml:"priority"`
	Region          *string `toml:"region"`
	VisibleIdle     bool    `toml:"visible_idle"`
	VisibleBlocker  bool    `toml:"visible_blocker"`
	VisibleWorking  bool    `toml:"visible_working"`
	SkipStateUpdate bool    `toml:"skip_state_update"`
	Gate
}

// Gate is a set of conditions that must all hold: every contains, regex and
// line_regex, every nested all gate, one of the any gates, none of the not
// gates.
type Gate struct {
	All       []Gate   `toml:"all"`
	Any       []Gate   `toml:"any"`
	Not       []Gate   `toml:"not"`
	Contains  []string `toml:"contains"`
	Regex     []string `toml:"regex"`
	LineRegex []string `toml:"line_regex"`
}

const defaultRegion = "whole_recent"

func (r *Rule) region() string {
	if r.Region == nil {
		return defaultRegion
	}
	return *r.Region
}

func (r *Rule) state() State {
	if r.State == nil {
		return Unknown
	}
	return *r.State
}

// ParseManifest reads and validates one rule file.
func ParseManifest(content string) (*Manifest, error) {
	var m Manifest
	dec := toml.NewDecoder(strings.NewReader(content))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if err := m.validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

func (m *Manifest) validate() error {
	if m.Version != nil {
		if err := checkVersion(*m.Version); err != nil {
			return err
		}
	}
	if len(m.Rules) == 0 {
		return fmt.Errorf("manifest must contain at least one rule")
	}
	if len(m.Rules) > maxRules {
		return fmt.Errorf("manifest contains %d rules, max is %d", len(m.Rules), maxRules)
	}
	c := &complexity{}
	for i := range m.Rules {
		if err := m.validateRule(&m.Rules[i], c); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manifest) validateRule(r *Rule, c *complexity) error {
	if strings.TrimSpace(r.ID) == "" {
		return fmt.Errorf("manifest rule id must not be empty")
	}
	if r.State != nil && !validState(*r.State) {
		return fmt.Errorf("rule %s has unknown state %q", r.ID, *r.State)
	}
	if err := r.validateSkip(); err != nil {
		return err
	}
	region := strings.TrimSpace(r.region())
	if !validRegion(region) {
		return fmt.Errorf("rule %s uses invalid region: %s", r.ID, region)
	}
	if _, ok := topLinesCount(region); ok && m.MinEngineVersion != nil && *m.MinEngineVersion < topLinesEngine {
		return fmt.Errorf("rule %s uses top_non_empty_lines but min_engine_version is below %d", r.ID, topLinesEngine)
	}
	if err := validateGate(&r.Gate, "rule", 0, c); err != nil {
		return fmt.Errorf("rule %s has invalid matcher gates: %w", r.ID, err)
	}
	return nil
}

func (r *Rule) validateSkip() error {
	if !r.SkipStateUpdate {
		return nil
	}
	if r.State == nil || *r.State != Unknown {
		return fmt.Errorf("rule %s uses skip_state_update without state = \"unknown\"", r.ID)
	}
	if r.VisibleIdle || r.VisibleBlocker || r.VisibleWorking {
		return fmt.Errorf("rule %s uses skip_state_update with visible state evidence", r.ID)
	}
	return nil
}

func validState(s State) bool { return s == Idle || s == Working || s == Blocked || s == Unknown }

// checkVersion accepts dotted decimal numbers such as 2026.12.05.2.
func checkVersion(v string) error {
	v = strings.TrimSpace(v)
	if v == "" {
		return fmt.Errorf("version must not be empty")
	}
	for _, seg := range strings.Split(v, ".") {
		if seg == "" {
			return fmt.Errorf("version %q contains an empty segment", v)
		}
		for _, c := range seg {
			if c < '0' || c > '9' {
				return fmt.Errorf("version %q must be dotted numeric", v)
			}
		}
		if len(seg) > 19 || len(seg) == 19 && seg > "18446744073709551615" {
			return fmt.Errorf("version %q contains an oversized segment", v)
		}
	}
	return nil
}

type complexity struct{ gates, matchers int }

func (g *Gate) positive() bool {
	return len(g.Contains)+len(g.Regex)+len(g.LineRegex)+len(g.All)+len(g.Any) > 0
}

func (g *Gate) anyMatcher() bool { return g.positive() || len(g.Not) > 0 }

func validateGate(g *Gate, context string, depth int, c *complexity) error {
	if err := enter(g, context, depth, c); err != nil {
		return err
	}
	if !g.positive() {
		return fmt.Errorf("%s must contain a positive matcher", context)
	}
	return validateChildren(g, context, "", depth, c)
}

// validateNot checks a gate inside not, where a lone nested not is enough.
func validateNot(g *Gate, depth int, c *complexity) error {
	if err := enter(g, "not gate", depth, c); err != nil {
		return err
	}
	if !g.anyMatcher() {
		return fmt.Errorf("not gate must contain a matcher")
	}
	return validateChildren(g, "not gate", "not ", depth, c)
}

// enter counts the gate and checks depth, size and patterns.
func enter(g *Gate, context string, depth int, c *complexity) error {
	if depth > maxGateDepth {
		return fmt.Errorf("%s exceeds max gate depth %d", context, maxGateDepth)
	}
	c.gates++
	if c.gates > maxTotalGates {
		return fmt.Errorf("manifest exceeds max gate count %d", maxTotalGates)
	}
	if err := checkMatcherLimits(g, context, c); err != nil {
		return err
	}
	return checkPatterns(g, context)
}

func checkMatcherLimits(g *Gate, context string, c *complexity) error {
	n := len(g.Contains) + len(g.Regex) + len(g.LineRegex)
	if n > maxMatchersPerGate {
		return fmt.Errorf("%s has %d direct matchers, max is %d", context, n, maxMatchersPerGate)
	}
	c.matchers += n
	if c.matchers > maxTotalMatchers {
		return fmt.Errorf("manifest exceeds max matcher count %d", maxTotalMatchers)
	}
	for _, list := range [][]string{g.Contains, g.Regex, g.LineRegex} {
		for _, v := range list {
			if utf8.RuneCountInString(v) > maxMatcherChars {
				return fmt.Errorf("%s matcher exceeds max length %d", context, maxMatcherChars)
			}
		}
	}
	return nil
}

func checkPatterns(g *Gate, context string) error {
	for field, list := range map[string][]string{"regex": g.Regex, "line_regex": g.LineRegex} {
		for _, p := range list {
			if _, err := compilePattern(p); err != nil {
				return fmt.Errorf("%s contains invalid %s pattern %q: %w", context, field, p, err)
			}
		}
	}
	return nil
}

// validateChildren checks the nested gates. prefix is "not " below a not gate.
func validateChildren(g *Gate, context, prefix string, depth int, c *complexity) error {
	for i := range g.All {
		if err := validateGate(&g.All[i], prefix+"all gate", depth+1, c); err != nil {
			return err
		}
	}
	for i := range g.Any {
		if err := validateGate(&g.Any[i], prefix+"any gate", depth+1, c); err != nil {
			return err
		}
	}
	for i := range g.Not {
		if !g.Not[i].anyMatcher() {
			return fmt.Errorf("%s contains an empty not gate", context)
		}
		if err := validateNot(&g.Not[i], depth+1, c); err != nil {
			return err
		}
	}
	return nil
}
