package agent

import (
	"strings"
	"unicode/utf8"
)

// Reasons for a result without a matching rule.
const fallbackKnownAgentIdle = "default_known_agent_idle_fallback"

// compiledGate is a Gate with its patterns compiled and needles lowercased.
type compiledGate struct {
	all, any, not    []*compiledGate
	contains         []string
	regex, lineRegex []*matcher
}

func compileGate(g *Gate) (*compiledGate, error) {
	c := &compiledGate{}
	for _, n := range g.Contains {
		c.contains = append(c.contains, strings.ToLower(n))
	}
	var err error
	if c.regex, err = compileAll(g.Regex); err != nil {
		return nil, err
	}
	if c.lineRegex, err = compileAll(g.LineRegex); err != nil {
		return nil, err
	}
	for _, set := range []struct {
		from []Gate
		to   *[]*compiledGate
	}{{g.All, &c.all}, {g.Any, &c.any}, {g.Not, &c.not}} {
		for i := range set.from {
			n, err := compileGate(&set.from[i])
			if err != nil {
				return nil, err
			}
			*set.to = append(*set.to, n)
		}
	}
	return c, nil
}

func compileAll(patterns []string) ([]*matcher, error) {
	var out []*matcher
	for _, p := range patterns {
		m, err := compilePattern(p)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// matches evaluates the gate; lower is the lowercased text for contains.
func (g *compiledGate) matches(text, lower string) bool {
	for _, n := range g.contains {
		if !strings.Contains(lower, n) {
			return false
		}
	}
	for _, m := range g.regex {
		if !m.match(text) {
			return false
		}
	}
	if len(g.lineRegex) > 0 && !g.lineRegexMatch(text) {
		return false
	}
	for _, n := range g.all {
		if !n.matches(text, lower) {
			return false
		}
	}
	if len(g.any) > 0 && !anyMatches(g.any, text, lower) {
		return false
	}
	return !anyMatches(g.not, text, lower)
}

func anyMatches(gates []*compiledGate, text, lower string) bool {
	for _, n := range gates {
		if n.matches(text, lower) {
			return true
		}
	}
	return false
}

func (g *compiledGate) lineRegexMatch(text string) bool {
	lines := splitLines(text)
	for _, m := range g.lineRegex {
		found := false
		for _, l := range lines {
			if m.match(l) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// Source tells which file the rules came from.
type Source struct {
	Kind string // "bundled", "downloaded" or "override"
	Path string // the file, empty for bundled rules
}

// Label is the text shown for the source.
func (s Source) Label() string {
	switch s.Kind {
	case "override":
		return s.Path
	case "downloaded":
		return s.Kind + " " + s.Path
	}
	return s.Kind
}

// Matched names the rule that decided.
type Matched struct {
	ID       string
	Priority int32
	Region   string
	State    State
}

// Evaluated is the outcome of one rule, matched or not.
type Evaluated struct {
	ID       string
	Priority int32
	Region   string
	State    State
	Matched  bool
	// RegionBytes and RegionPreview show what the rule saw.
	RegionBytes   int
	RegionPreview string
	Gate          Gate // the conditions of the rule
}

// Explain is a detection with the reasons for it.
type Explain struct {
	Agent                                       string
	State                                       State
	Source                                      Source
	Matched                                     *Matched
	VisibleIdle, VisibleBlocker, VisibleWorking bool
	SkipStateUpdate                             bool
	SkippedUpdateReason                         string
	FallbackReason                              string
	Evaluated                                   []Evaluated
	Warning                                     string
	Version                                     string
}

// evaluate runs every rule of m against in. The highest priority wins, the
// earlier rule on a tie. Without a match a known agent counts as idle.
func (l *Loaded) evaluate(in Input) Explain {
	ex := Explain{Agent: l.Manifest.ID, Source: l.Source, Warning: l.Warning}
	if l.Manifest.Version != nil {
		ex.Version = strings.TrimSpace(*l.Manifest.Version)
	}
	best := -1
	for i := range l.Manifest.Rules {
		rule := &l.Manifest.Rules[i]
		text := regionText(in, rule.region())
		hit := l.rules[i].matches(text, strings.ToLower(text))
		ex.Evaluated = append(ex.Evaluated, Evaluated{
			ID: rule.ID, Priority: rule.Priority, Region: rule.region(), State: rule.state(),
			Matched: hit, RegionBytes: len(text), RegionPreview: preview(text), Gate: rule.Gate,
		})
		if hit && (best < 0 || l.Manifest.Rules[best].Priority < rule.Priority) {
			best = i
		}
	}
	if best < 0 {
		ex.State, ex.FallbackReason = Idle, fallbackKnownAgentIdle
		return ex
	}
	ex.applyRule(&l.Manifest.Rules[best])
	return ex
}

func (ex *Explain) applyRule(r *Rule) {
	st := r.state()
	ex.State = st
	ex.Matched = &Matched{ID: r.ID, Priority: r.Priority, Region: r.region(), State: st}
	ex.VisibleIdle = r.VisibleIdle && st == Idle
	ex.VisibleBlocker = r.VisibleBlocker && st == Blocked
	ex.VisibleWorking = r.VisibleWorking && st == Working
	ex.SkipStateUpdate = r.SkipStateUpdate
	if r.SkipStateUpdate {
		ex.SkippedUpdateReason = "matched_rule:" + r.ID
	}
}

func preview(text string) string {
	const maxChars = 240
	if utf8.RuneCountInString(text) <= maxChars {
		return text
	}
	return string([]rune(text)[:maxChars]) + "..."
}
