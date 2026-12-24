// What scripts report about panes and spaces follows herdr
// (src/app/api/panes.rs, workspaces.rs, src/metadata_tokens.rs and
// src/terminal/metadata.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"fmt"
	"maps"
	"strings"
	"time"
	"unicode"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	maxMetaText     = 80 // characters of a source, title, name, label or value
	maxMetaKey      = 32
	maxTokensAtOnce = 16
	maxTokens       = 32
	maxSources      = 32 // sources with a number or with a title and labels
	maxTTL          = 86_400_000
)

func init() {
	methods[api.MethodPaneReportMetadata] = handle((*client).paneMetadata)
	methods[api.MethodSpaceReportMetadata] = handle((*client).spaceMetadata)
}

// metadata is what scripts report about one pane or space. Server.mu guards it.
type metadata struct {
	seqs   map[string]uint64 // last number of each source
	tokens map[string]token
	shown  map[string]*presented // of panes only, by source
	count  uint64                // of reports, to tell which is newer
	timer  *time.Timer
}

type token struct {
	value   string
	expires time.Time // zero for never
}

// presented is the title and labels of one source.
type presented struct {
	agent, appliesTo string // guards
	title, name      string
	titleAt, nameAt  uint64
	labels           map[string]label
	expires          time.Time
}

type label struct {
	text string
	at   uint64
}

func expired(t, now time.Time) bool { return !t.IsZero() && !now.Before(t) }

// metaText returns s without control characters, trimmed and cut.
func metaText(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "")))
	if r := []rune(s); len(r) > maxMetaText {
		s = string(r[:maxMetaText])
	}
	return strings.TrimSpace(s)
}

func metaName(s, more string, max int) bool {
	return s != "" && len(s) <= max && !strings.ContainsFunc(s, func(r rune) bool {
		return !(r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r))) && !strings.ContainsRune(more, r)
	})
}

// metaReport is a checked report.
type metaReport struct {
	source, agent, appliesTo string
	title, name              string
	labels                   map[string]string
	tokens                   map[string]string // "" removes
	clearTitle, clearName    bool
	clearLabels              bool
	seq                      *uint64
	ttl                      time.Duration
}

func checkReport(source string, tokens map[string]*string, seq, ttl *uint64) (metaReport, error) {
	r := metaReport{source: strings.TrimSpace(source), seq: seq, tokens: map[string]string{}}
	if !metaName(r.source, ":._-", maxMetaText) {
		return r, invalid("the source has 1 to %d letters, digits, colons, dots, underscores or hyphens", maxMetaText)
	}
	if ttl != nil {
		if *ttl < 1 || *ttl > maxTTL {
			return r, invalid("the time to live is 1 to %d milliseconds", maxTTL)
		}
		r.ttl = time.Duration(*ttl) * time.Millisecond
	}
	if len(tokens) > maxTokensAtOnce {
		return r, invalid("a report changes at most %d tokens", maxTokensAtOnce)
	}
	for key, v := range tokens {
		if !metaName(key, "_-", maxMetaKey) {
			return r, invalid("a token name has 1 to %d letters, digits, underscores or hyphens", maxMetaKey)
		}
		r.tokens[key] = ""
		if v != nil {
			r.tokens[key] = metaText(*v)
		}
	}
	return r, nil
}

func checkPaneReport(p api.PaneReportMetadata) (metaReport, error) {
	r, err := checkReport(p.Source, p.Tokens, p.Seq, p.TTL)
	if err != nil {
		return r, err
	}
	r.agent = metaText(p.Agent)
	r.appliesTo = strings.TrimSpace(p.AppliesToSource)
	if r.appliesTo != "" && !metaName(r.appliesTo, ":._-", maxMetaText) {
		return r, invalid("the source it applies to is not a source")
	}
	r.title, r.name = metaText(p.Title), metaText(p.DisplayAgent)
	r.clearTitle, r.clearName, r.clearLabels = p.ClearTitle, p.ClearDisplayAgent, p.ClearStateLabels
	if p.Title != "" && p.ClearTitle || p.DisplayAgent != "" && p.ClearDisplayAgent ||
		len(p.StateLabels) > 0 && p.ClearStateLabels {
		return r, invalid("a field cannot be set and cleared at once")
	}
	r.labels = map[string]string{}
	for status, text := range p.StateLabels {
		switch status = strings.ToLower(strings.TrimSpace(status)); status {
		case api.AgentIdle, api.AgentWorking, api.AgentBlocked, api.AgentDone, api.AgentUnknown:
		default:
			return r, invalid("a state label is for idle, working, blocked, done or unknown")
		}
		if text = metaText(text); text != "" {
			r.labels[status] = text
		}
	}
	if len(r.tokens) == 0 && !r.presents() {
		return r, invalid("nothing to set or clear")
	}
	return r, nil
}

// presents reports whether r changes the title, the name or the labels.
func (r metaReport) presents() bool {
	return r.title != "" || r.name != "" || len(r.labels) > 0 || r.clearTitle || r.clearName || r.clearLabels
}

// fresh reports whether r is newer than the last report of its source.
func (m *metadata) fresh(r metaReport) bool {
	if r.seq == nil {
		return true
	}
	last, ok := m.seqs[r.source]
	return !ok || *r.seq > last
}

// apply takes a report that fits the limits.
func (m *metadata) apply(r metaReport, now time.Time) error {
	m.prune(now)
	if !m.fresh(r) {
		return nil
	}
	if err := m.room(r); err != nil {
		return err
	}
	if r.seq != nil {
		if m.seqs == nil {
			m.seqs = map[string]uint64{}
		}
		m.seqs[r.source] = *r.seq
	}
	var until time.Time
	if r.ttl > 0 {
		until = now.Add(r.ttl)
	}
	for key, v := range r.tokens {
		if v == "" {
			delete(m.tokens, key)
			continue
		}
		if m.tokens == nil {
			m.tokens = map[string]token{}
		}
		m.tokens[key] = token{v, until}
	}
	if r.presents() {
		m.present(r, until)
	}
	return nil
}

func (m *metadata) room(r metaReport) error {
	keys := maps.Clone(m.tokens)
	if keys == nil {
		keys = map[string]token{}
	}
	for key, v := range r.tokens {
		if v == "" {
			delete(keys, key)
		} else {
			keys[key] = token{}
		}
	}
	if len(keys) > maxTokens {
		return invalid("there are at most %d tokens", maxTokens)
	}
	if _, ok := m.seqs[r.source]; !ok && r.seq != nil && len(m.seqs) >= maxSources {
		return invalid("at most %d sources number their reports", maxSources)
	}
	if _, ok := m.shown[r.source]; !ok && r.presents() && len(m.shown) >= maxSources {
		return invalid("at most %d sources set titles and labels", maxSources)
	}
	return nil
}

// present replaces what the source shows, or changes it if the report clears.
func (m *metadata) present(r metaReport, until time.Time) {
	m.count++
	e := m.shown[r.source]
	clearing := r.clearTitle || r.clearName || r.clearLabels
	if e == nil || !clearing {
		e = &presented{expires: until}
		if m.shown == nil {
			m.shown = map[string]*presented{}
		}
		m.shown[r.source] = e
	}
	e.clear(r)
	e.set(r, m.count)
	if clearing && (r.title != "" || r.name != "" || len(r.labels) > 0 || r.ttl > 0) {
		e.expires = until
	}
	if !clearing || r.agent != "" {
		e.agent = r.agent
	}
	if !clearing || r.appliesTo != "" {
		e.appliesTo = r.appliesTo
	}
}

func (e *presented) clear(r metaReport) {
	if r.clearTitle {
		e.title = ""
	}
	if r.clearName {
		e.name = ""
	}
	if r.clearLabels {
		e.labels = nil
	}
}

func (e *presented) set(r metaReport, at uint64) {
	if r.title != "" {
		e.title, e.titleAt = r.title, at
	}
	if r.name != "" {
		e.name, e.nameAt = r.name, at
	}
	for status, text := range r.labels {
		if e.labels == nil {
			e.labels = map[string]label{}
		}
		e.labels[status] = label{text, at}
	}
}

// prune drops what has expired.
func (m *metadata) prune(now time.Time) {
	maps.DeleteFunc(m.tokens, func(_ string, t token) bool { return expired(t.expires, now) })
	maps.DeleteFunc(m.shown, func(_ string, e *presented) bool { return expired(e.expires, now) })
}

// next returns when the next part expires, zero for never.
func (m *metadata) next() (next time.Time) {
	earlier := func(t time.Time) {
		if !t.IsZero() && (next.IsZero() || t.Before(next)) {
			next = t
		}
	}
	for _, t := range m.tokens {
		earlier(t.expires)
	}
	for _, e := range m.shown {
		earlier(e.expires)
	}
	return next
}

func (m *metadata) values(now time.Time) map[string]string {
	out := map[string]string{}
	for key, t := range m.tokens {
		if !expired(t.expires, now) {
			out[key] = t.value
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// visible reports whether what the source shows fits a pane with this agent
// and session source. A report of an integration needs its agent.
func (e *presented) visible(from string, now time.Time, agent, session string) bool {
	if own, ok := strings.CutPrefix(from, "qcrew:"); ok && own != agent {
		return false
	}
	return !expired(e.expires, now) && (e.agent == "" || strings.EqualFold(e.agent, agent)) &&
		(e.appliesTo == "" || e.appliesTo == session)
}

// view returns what counts for a pane with this agent and session source, nil
// for nothing. Of each field the newest report wins.
func (m *metadata) view(now time.Time, agent, session string) *api.Reported {
	var top presented
	for from, e := range m.shown {
		if e.visible(from, now, agent, session) {
			top.merge(e)
		}
	}
	out := api.Reported{Title: top.title, DisplayAgent: top.name, Tokens: m.values(now)}
	for status, l := range top.labels {
		if out.StateLabels == nil {
			out.StateLabels = map[string]string{}
		}
		out.StateLabels[status] = l.text
	}
	if out.Title == "" && out.DisplayAgent == "" && out.StateLabels == nil && out.Tokens == nil {
		return nil
	}
	return &out
}

// merge takes the fields of from that are newer.
func (e *presented) merge(from *presented) {
	if from.title != "" && from.titleAt > e.titleAt {
		e.title, e.titleAt = from.title, from.titleAt
	}
	if from.name != "" && from.nameAt > e.nameAt {
		e.name, e.nameAt = from.name, from.nameAt
	}
	for status, l := range from.labels {
		if l.at > e.labels[status].at {
			if e.labels == nil {
				e.labels = map[string]label{}
			}
			e.labels[status] = l
		}
	}
}

// scriptReport returns what scripts say about p. The caller holds s.mu.
func (p *pane) scriptReport(agent string) *api.Reported {
	source := ""
	if s := p.session(); s != nil {
		source = s.Source
	}
	return p.meta.view(time.Now(), agent, source)
}

// spaceTokens returns the values of the spaces. The caller holds s.mu.
func (s *Server) spaceTokens() map[state.ID]map[string]string {
	var out map[state.ID]map[string]string
	for id, m := range s.spaceMeta {
		if _, err := s.session.FindSpace(id); err != nil {
			delete(s.spaceMeta, id)
		} else if v := m.values(time.Now()); v != nil {
			if out == nil {
				out = map[state.ID]map[string]string{}
			}
			out[id] = v
		}
	}
	return out
}

// expire tells clients once the next part of m has expired. The caller holds
// s.mu.
func (s *Server) expire(m *metadata, note func() error) {
	if m.timer != nil {
		m.timer.Stop()
	}
	next := m.next()
	if next.IsZero() {
		return
	}
	m.timer = time.AfterFunc(time.Until(next), func() {
		defer s.guard("metadata")
		// A pane or space that is gone has no one to tell.
		_ = s.update(launch{}, func() error {
			m.prune(time.Now())
			s.expire(m, note)
			return note()
		})
	})
}

func (c *client) paneMetadata(p api.PaneReportMetadata) (any, error) {
	r, err := checkPaneReport(p)
	if err != nil {
		return nil, err
	}
	return nil, c.s.update(launch{}, func() error {
		target := c.s.panes[p.Pane]
		if target == nil {
			return fmt.Errorf("%w: pane %q", state.ErrNotFound, truncate(string(p.Pane), 64))
		}
		if err := target.meta.apply(r, time.Now()); err != nil {
			return err
		}
		note := func() error { return c.s.session.NotePane(p.Pane, state.EvPaneUpdated, 0) }
		c.s.expire(&target.meta, note)
		return note()
	})
}

func (c *client) spaceMetadata(p api.SpaceReportMetadata) (any, error) {
	r, err := checkReport(p.Source, p.Tokens, p.Seq, p.TTL)
	if err != nil {
		return nil, err
	}
	if len(r.tokens) == 0 {
		return nil, invalid("nothing to set or clear")
	}
	return nil, c.s.update(launch{}, func() error {
		if _, err := c.s.session.FindSpace(p.Space); err != nil {
			return err
		}
		m := c.s.spaceMeta[p.Space]
		if m == nil {
			m = &metadata{}
		}
		if err := m.apply(r, time.Now()); err != nil {
			return err
		}
		if c.s.spaceMeta == nil {
			c.s.spaceMeta = map[state.ID]*metadata{}
		}
		c.s.spaceMeta[p.Space] = m
		note := func() error { return c.s.session.NoteSpaceMetadata(p.Space) }
		c.s.expire(m, note)
		return note()
	})
}
