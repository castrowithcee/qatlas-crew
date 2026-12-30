package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"

	"github.com/castrowithcee/qatlas-crew/internal/notify"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// How the sources of snippets stand after a round: what the status line and the
// settings show, and when a toast tells about it.

type syncLevel int

const (
	syncOK syncLevel = iota
	syncWarn
	syncFail // the person has something to do
)

// syncStand is one connected source. An empty name stands for the list of sources itself.
type syncStand struct {
	name        string
	own         bool
	level       syncLevel
	kind        snippetsource.Kind // of the problem, empty without one
	state       snippetsource.State
	transferred time.Time
}

// passing are the problems that pass without the person doing anything.
var passing = []snippetsource.Kind{snippetsource.ProblemCancelled, snippetsource.ProblemUnreachable,
	snippetsource.ProblemBusy, snippetsource.ProblemGitBusy, snippetsource.ProblemNoRepository,
	snippetsource.ProblemOther}

// syncCauses are our own words for a problem: the text of Git or of a server may hold an address.
var syncCauses = map[snippetsource.Kind]string{
	snippetsource.ProblemUnreachable:    "The server cannot be reached.",
	snippetsource.ProblemNoAccess:       "Access is missing.",
	snippetsource.ProblemReadOnly:       "Your access may not write there.",
	snippetsource.ProblemUnknownHostKey: "The server is not known yet.",
	snippetsource.ProblemChangedHostKey: "The key of the server has changed.",
	snippetsource.ProblemTokenStore:     "The token store cannot be opened.",
	snippetsource.ProblemRejected:       "The server refused the changes.",
	snippetsource.ProblemDiverged:       "A file differs here and there.",
	snippetsource.ProblemUnfinished:     "Git work in the folder is unfinished.",
	snippetsource.ProblemOtherBranch:    "The folder is on another branch.",
	snippetsource.ProblemDetached:       "The folder is on no branch.",
	snippetsource.ProblemGitBusy:        "Git is busy in the folder.",
	snippetsource.ProblemNoGit:          "Git is not installed.",
	snippetsource.ProblemCredentials:    "The address holds credentials.",
	snippetsource.ProblemNoToken:        "The token is gone.",
	snippetsource.ProblemNewer:          "A newer version wrote a file, update qcrew.",
	snippetsource.ProblemDamaged:        "A file cannot be read.",
	snippetsource.ProblemUnsent:         "Your changes there are never sent.",
	snippetsource.ProblemProvided:       "Nothing is sent to the repository of Qatlas.",
}

// standsOf are the connected sources as they are now, or why the list of them cannot be read.
func standsOf(sources []snippetsource.Source, err error) []syncStand {
	if err != nil {
		var p *snippetsource.Problem
		if !errors.As(err, &p) {
			p = &snippetsource.Problem{Kind: snippetsource.ProblemOther}
		}
		return []syncStand{{level: levelOf(p.Kind), kind: p.Kind, state: snippetsource.StateFailed}}
	}
	var out []syncStand
	for _, s := range sources {
		stand := syncStand{name: s.Name, own: s.Own, state: s.State, transferred: s.Transferred}
		switch {
		case s.Problem != nil:
			stand.level, stand.kind = levelOf(s.Problem.Kind), s.Problem.Kind
		case s.State != snippetsource.StateUpToDate:
			stand.level = syncWarn
		}
		out = append(out, stand)
	}
	return out
}

func levelOf(k snippetsource.Kind) syncLevel {
	if slices.Contains(passing, k) {
		return syncWarn
	}
	return syncFail
}

func (s syncStand) cause() string {
	switch {
	case s.kind != "":
		if text := syncCauses[s.kind]; text != "" {
			return text
		}
		return "The transfer failed."
	case s.state == snippetsource.StateNew:
		return "Not synced yet."
	case s.state == snippetsource.StatePending:
		return "Changes wait to be sent."
	}
	return ""
}

func (m *Model) standName(s syncStand) string {
	switch {
	case s.name == "":
		return "List of sources"
	case s.own:
		return "Your snippets"
	}
	return m.method.Truncate(clean(s.name, false), 40, "…")
}

// syncSummary is the worst of the stands, and when the one transferred longest ago was, zero if one never was.
func syncSummary(stands []syncStand) (worst syncStand, last time.Time) {
	for i, s := range stands {
		if i == 0 || s.level > worst.level {
			worst = s
		}
		if i == 0 || s.transferred.Before(last) {
			last = s.transferred
		}
	}
	return worst, last
}

// takeStands keeps what a round found and tells of a new cause the person has to act on.
func (m *Model) takeStands(stands []syncStand) {
	t := &m.sources.sync
	t.stands = stands
	told := map[string]bool{}
	for _, s := range stands {
		key := s.name + "\x00" + string(s.kind)
		switch s.level {
		case syncFail:
			if !t.told[key] {
				m.alerts.toasts.Add(m.now(), notify.Toast{Level: notify.Failure, Title: "Snippet sync: " + m.standName(s),
					Body: s.cause() + " See Settings, Snippets."})
				m.tellDue()
			}
			told[key] = true
		case syncWarn:
			// A passing problem in between must not tell an old cause again.
			for old := range t.told {
				if strings.HasPrefix(old, s.name+"\x00") {
					told[old] = true
				}
			}
		}
	}
	t.told = told
}

// ago says how long ago at was.
func (m *Model) ago(at time.Time) string {
	switch d := m.now().Sub(at); {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	default:
		return fmt.Sprintf("%d days ago", int(d/(24*time.Hour)))
	}
}

// syncText says how the transfer stands: the cause, then when it last worked.
func (m *Model) syncText() string {
	t := m.sources.sync
	worst, last := syncSummary(t.stands)
	var out []string
	if cause := worst.cause(); worst.level != syncOK && cause != "" {
		out = append(out, m.standName(worst)+": "+cause)
	}
	if t.running {
		out = append(out, "Syncing now.")
	}
	if !last.IsZero() {
		out = append(out, "Synced "+m.ago(last)+".")
	}
	return strings.Join(out, " ")
}

// syncItems is the line of the settings about the transfer, none without a connected source.
func (m *Model) syncItems() []settingsItem {
	if len(m.sources.sync.stands) == 0 {
		return nil
	}
	every := fmt.Sprintf(" Crew syncs by itself: at its start, after your changes and every %d minutes.",
		int(syncEvery/time.Minute))
	return []settingsItem{{label: "Sync", hint: m.syncText() + every}}
}

// syncLook is the icon and color of a level, each with a shape of its own.
func syncLook(level syncLevel) (tui.IconName, uv.Style) {
	switch level {
	case syncWarn:
		return icons.Warning, changedStyle()
	case syncFail:
		return icons.CircleCross, behindStyle()
	}
	return icons.Check, aheadStyle()
}

// statusSnippetParts are the icons of the status line about snippets, the one that gives way first at the end.
func (m *Model) statusSnippetParts() []statusPart {
	if m.side.SnippetsDir == "" {
		return nil
	}
	part := func(action string, name tui.IconName, style uv.Style) statusPart {
		out := statusPart{action: action, spans: []span{{" " + m.iconStyles().Icon(name) + " ", style}}}
		out.at = Rect{Width: m.spansWidth(out.spans), Height: 1}
		return out
	}
	var out []statusPart
	if stands := m.sources.sync.stands; len(stands) > 0 {
		worst, _ := syncSummary(stands)
		name, style := syncLook(worst.level)
		out = append(out, part(statusSync, name, style))
	}
	if m.inFiles() { // there is no pane for them
		return out
	}
	return append(out, part(statusSnippets, look.IconSnippet, uv.Style{}))
}

// snippetSection is where the settings show the snippets. It is looked up here, as a click can lead to the settings,
// which a variable initialized with their sections cannot.
var snippetSection int

func init() {
	snippetSection = slices.IndexFunc(settingsSections, func(s settingsSection) bool { return s.name == sectionSnippets })
}

func (m *Model) openSnippetSettings() { m.openSettingsAt(snippetSection) }

// overviewStands reads the stands after a round.
func overviewStands(ctx context.Context, manager *snippetsource.Manager) []syncStand {
	return standsOf(connected(ctx, manager))
}
