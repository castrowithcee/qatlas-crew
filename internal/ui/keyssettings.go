package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The section Keys: every action with its keys, which are recorded by pressing them.

const (
	sectionKeys = "Keys"
	// keySearchField is the typed value that filters the section. It is no setting.
	keySearchField = "keys.search"
	keyRemoveMark  = " ×"
)

// keysSection is what the section Keys keeps while it shows.
type keysSection struct {
	query string // what is typed into its search field
	found string // the pressed key it is searched by, "" for none
	// capture takes the next key instead of the question that is open, nil if none is recorded.
	capture func(m *Model, name string)
	held    rune // the key that was recorded last, whose repeats answer nothing
}

func (s keysSection) filtered() bool { return s.query != "" || s.found != "" }

// recordKey takes every key while one is recorded: only esc cancels, and repeats are no further keys.
func (m *Model) recordKey(k hostKey) bool {
	d, ok := m.pop.(*dialog)
	if !ok {
		return false
	}
	p, ok := d.under.(*settingsPage)
	if !ok {
		return false
	}
	held := m.stillHeld(k)
	if p.keys.capture == nil && !(held && k.Code == p.keys.held) {
		return false
	}
	m.swallowed[k.Code] = true
	switch {
	case held:
	case k.Code == tea.KeyEscape:
		d.refuse(m)
	default:
		take := p.keys.capture
		p.keys.capture, p.keys.held = nil, k.Code
		d.close(m)
		take(m, keyName(k.Key))
	}
	return true
}

// recordFor asks for a key and gives its name to take.
func (m *Model) recordFor(p *settingsPage, title, what string, take func(m *Model, name string)) {
	p.keys.capture = take
	m.show(&dialog{title: title, lines: []string{"Press the key now.", what, "Esc cancels."},
		buttons: []string{"Cancel"}, picks: []func(*Model){nil}, under: p,
		refused: func(*Model) { p.keys.capture = nil }})
}

// addKey records a key for the row, first asking whether it follows the prefix if both can be.
func (m *Model) addKey(p *settingsPage, r config.KeyRow) {
	switch {
	case r.Name == config.TargetPrefix || r.Name == config.TargetPrompt || r.Navigate:
		m.recordKeyOf(p, r, false)
	default:
		m.show(&dialog{title: "Key for " + r.Help, under: p,
			lines:   []string{"Press it after the prefix, or on its own with ctrl or alt, or f1 to f12."},
			buttons: []string{"After the prefix", "On its own", "Cancel"},
			picks: []func(*Model){func(m *Model) { m.recordKeyOf(p, r, true) },
				func(m *Model) { m.recordKeyOf(p, r, false) }, nil}})
	}
}

func (m *Model) recordKeyOf(p *settingsPage, r config.KeyRow, after bool) {
	what := "The key acts on its own."
	switch {
	case after:
		what = "The key acts after the prefix."
	case r.Navigate:
		what = "The key acts in navigate mode."
	}
	m.recordFor(p, "Key for "+r.Help, what, func(m *Model, name string) {
		spec := name
		if after {
			spec = "prefix+" + name
		}
		m.askKey(p, r, after, p.file.Config.CheckKey(r.Name, spec))
	})
}

// askKey says what the recorded key would mean and asks what to do with it. Whatever has the key keeps it unless the
// user moves it here; Cancel is chosen then.
func (m *Model) askKey(p *settingsPage, r config.KeyRow, after bool, check config.KeyCheck) {
	lines := []string{standOut + clean(check.Spec, false) + standOutEnd}
	usable := false
	switch {
	case check.Invalid != "":
		lines = append(lines, clean(fmt.Sprintf("%s %s.", check.Spec, check.Invalid), false))
	case check.Present:
		lines = append(lines, r.Help+" has this key already.")
	default:
		usable = true
		if why := stuck(check.Holders); why != "" {
			lines, usable = append(lines, why), false
		} else if len(check.Holders) > 0 {
			lines = append(lines, takenQuestion(check.Holders))
		}
		if usable {
			lines = append(lines, check.Warnings...)
		}
	}
	d := &dialog{title: "Key for " + r.Help, lines: lines, under: p,
		buttons: []string{"Another key", "Cancel"},
		picks:   []func(*Model){func(m *Model) { m.recordKeyOf(p, r, after) }, nil}}
	if usable {
		label := "Use this key"
		if len(check.Holders) > 0 {
			label = "Move here"
		}
		d.buttons = append([]string{label}, d.buttons...)
		d.picks = append([]func(*Model){func(m *Model) {
			m.writeKeys(p, func(f config.File) error { return f.AddKey(r.Name, check.Spec, len(check.Holders) > 0) })
		}}, d.picks...)
		if len(check.Holders) > 0 {
			d.at = len(d.buttons) - 1
		}
	}
	m.show(d)
}

// stuck says why a holder cannot give up its key, "" if all can.
func stuck(holders []config.KeyHolder) string {
	for _, h := range holders {
		switch {
		case h.Movable:
		case h.Name == config.CommandAction:
			return clean(fmt.Sprintf("Used by your command %q. Change it in config.yaml.", h.Command), false)
		case h.Name == config.TargetPrefix:
			return "It is the only prefix. Give the prefix another key first."
		}
	}
	return ""
}

func takenQuestion(holders []config.KeyHolder) string {
	if len(holders) == 1 && holders[0].Name == config.HolderActions {
		return "Used by the list of actions. Use it here all the same? The prefix and the menu still open the list."
	}
	return "Used by " + holderNames(holders) + ". Move it here?"
}

func holderNames(holders []config.KeyHolder) string {
	var names []string
	for _, h := range holders {
		name := ""
		switch h.Name {
		case config.TargetPrefix:
			name = "the prefix"
		case config.TargetPrompt:
			name = "the prompt editor"
		case config.HolderImagePaste:
			name = "pasting images"
		case config.HolderActions:
			name = "the list of actions"
		default:
			i := slices.IndexFunc(config.Actions, func(a config.Action) bool { return a.Name == h.Name })
			if i >= 0 {
				name = config.Actions[i].Help
			}
			if strings.HasSuffix(h.Spec, "1..9") {
				name += " (all of " + h.Spec + ")"
			}
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

// writeKeys changes the bindings in the file, reads it again and has the client and the server follow.
func (m *Model) writeKeys(p *settingsPage, write func(config.File) error) {
	m.writeSettings(p, "keys", write)
}

func (m *Model) resetKey(p *settingsPage, r config.KeyRow) {
	var taken *config.KeyTakenError
	err := p.file.ResetKey(r.Name, false)
	if !errors.As(err, &taken) {
		m.writeKeys(p, func(config.File) error { return err })
		return
	}
	d := &dialog{title: "Reset " + r.Help + "?", under: p, buttons: []string{"Cancel"}, picks: []func(*Model){nil}}
	if why := stuck(taken.Check.Holders); why != "" {
		d.lines = []string{clean(taken.Check.Spec, false) + ": " + why}
	} else {
		d.lines = []string{clean(taken.Check.Spec, false) + " is used by " + holderNames(taken.Check.Holders) +
			". It moves back."}
		d.buttons = []string{"Move and reset", "Cancel"}
		d.picks = []func(*Model){func(m *Model) {
			m.writeKeys(p, func(f config.File) error { return f.ResetKey(r.Name, true) })
		}, nil}
		d.at = 1
	}
	m.show(d)
}

func (m *Model) resetAllKeys(p *settingsPage) {
	m.show(&dialog{title: "Reset all keys?", under: p, at: 1,
		lines: []string{"The prefix, the prompt editor and all actions get their defaults. Your commands stay.",
			"A copy of the file is kept beside it: " + clean(p.path, false) + ".bak-keys-<time>"},
		buttons: []string{"Reset all", "Cancel"},
		picks: []func(*Model){func(m *Model) {
			backup := ""
			m.writeKeys(p, func(f config.File) (err error) {
				backup, err = f.ResetBindings()
				return err
			})
			switch {
			case p.note != "":
			case backup == "":
				p.say(look.LevelHint, "", "All keys have their defaults already.")
			default:
				p.say(look.LevelSuccess, "", "The keys have their defaults. The file from before is "+clean(backup, false))
			}
			m.relayout()
		}, nil}})
}

// keyItems are the rows of the section, those of the search only.
func keyItems(m *Model, p *settingsPage) []settingsItem {
	all := settingsControl{label: "Reset all", tip: "Give every key its default", run: (*Model).resetAllKeys}
	search := p.keys.query
	if search == "" {
		search = "Search"
	}
	find := settingsControl{label: "Press a key", tip: "Find what has a key", run: (*Model).findKey}
	if p.keys.found != "" {
		find = settingsControl{label: "Key: " + clean(p.keys.found, false) + keyRemoveMark, tip: "Show all again",
			run: func(m *Model, p *settingsPage) { p.keys.found, p.first = "", 0 }}
	}
	out := []settingsItem{{key: keySearchField, label: "Find", hint: "Part of an action or of a key",
		controls: []settingsControl{{label: clean(search, false), kind: valueControl,
			run: func(m *Model, p *settingsPage) { p.edit(m, keySearchField, p.keys.query) }}}},
		{controls: []settingsControl{find, all}}}
	if m.side.Prompts != nil && m.side.Prompts.FromServer {
		out = append(out, settingsItem{hint: "This window has the keys of the server. Changes here are for this machine."})
	}
	return append(out, keyRows(p)...)
}

func keyRows(p *settingsPage) []settingsItem {
	var out []settingsItem
	rows := p.file.Config.KeyRows()
	words := strings.Fields(strings.ToLower(p.keys.query))
	add := func(title string, keep func(config.KeyRow) bool) {
		var items []settingsItem
		for _, r := range rows {
			if keep(r) && keyRowMatches(r, words, p.keys.found) {
				items = append(items, keyItem(r))
			}
		}
		if len(items) > 0 {
			out = append(append(out, settingsItem{label: title, head: true}), items...)
		}
	}
	for _, g := range config.Groups {
		add(string(g), func(r config.KeyRow) bool { return r.Group == g && r.Name != config.CommandAction })
	}
	add("Your commands", func(r config.KeyRow) bool { return r.Name == config.CommandAction })
	if out == nil {
		out = []settingsItem{{hint: "Nothing matches.\nEsc clears the search."}}
	}
	return out
}

func keyRowMatches(r config.KeyRow, words []string, found string) bool {
	if found != "" {
		last, size := utf8.DecodeLastRuneInString(found)
		ranged := ""
		if unicode.IsDigit(last) {
			ranged = found[:len(found)-size] + "1..9"
		}
		return slices.ContainsFunc(r.Keys, func(k string) bool {
			k = strings.TrimPrefix(k, "prefix+")
			return k == found || k == ranged
		})
	}
	return holdsAll(strings.Join(append([]string{r.Name, r.Help, r.Desc, r.Also}, r.Keys...), " "), words)
}

// keyItem is a row: a button for each key, which removes it, then those that add and reset.
func keyItem(r config.KeyRow) settingsItem {
	it := settingsItem{label: clean(r.Help, false), hint: clean(r.Desc, false)}
	if r.Name == config.CommandAction {
		it.hint, it.state = "Changed in config.yaml", clean(strings.Join(r.Keys, ", "), false)
		return it
	}
	if len(r.Keys) == 0 {
		it.state = "no key"
	}
	for _, spec := range r.Keys {
		it.controls = append(it.controls, settingsControl{label: clean(spec, false) + keyRemoveMark,
			tip: clean("Remove "+spec+" from "+r.Help, false),
			run: func(m *Model, p *settingsPage) {
				m.writeKeys(p, func(f config.File) error { return f.RemoveKey(r.Name, spec) })
			}})
	}
	add := settingsControl{label: "Add key", tip: "Record a key for " + r.Help,
		run: func(m *Model, p *settingsPage) { m.addKey(p, r) }}
	if r.Name == config.TargetPrompt {
		add.label = "Change"
	}
	it.controls = append(it.controls, add)
	if r.Changed {
		it.controls = append(it.controls, settingsControl{label: "Reset", tip: "Give " + r.Help + " its default",
			run: func(m *Model, p *settingsPage) { m.resetKey(p, r) }})
	}
	return it
}

// findKey records a key to search by.
func (m *Model) findKey(p *settingsPage) {
	m.recordFor(p, "Find a key", "The section shows what has it.", func(m *Model, name string) {
		p.keys.found, p.keys.query, p.first, p.at = name, "", 0, 0
		m.relayout()
	})
}

// searchKeys takes what is typed into the search field of the section, at once.
func (p *settingsPage) searchKeys() {
	if p.editing == keySearchField {
		p.keys.query, p.first = p.input.String(), 0
	}
}
