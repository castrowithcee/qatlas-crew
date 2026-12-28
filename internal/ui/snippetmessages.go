package ui

import (
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// What the form of a snippet says, and where.

// secretWarning never repeats what it found.
const secretWarning = "This looks like a password or token. It would stay in the history of the repository. " +
	"Better ask for it with {{token}}."

// secretAt is the part that holds what looks like a secret and was warned about, "" for none.
func (f *snippetForm) secretAt() string {
	switch {
	case !f.warned:
	case secretText.MatchString(f.body()):
		return partText
	case f.kind == kindScript && secretText.MatchString(f.args.String()):
		return partArgs
	}
	return ""
}

// warnOnce warns about a text that looks like a secret and reports whether it did. Saving once more keeps it.
func (f *snippetForm) warnOnce(text string) bool {
	if f.warned || !secretText.MatchString(text) {
		return false
	}
	f.warned = true
	return true
}

// messagesAt are the messages at the part key.
func (f *snippetForm) messagesAt(key string) (out []formMessage) {
	if msg, ok := f.msgs[key]; ok {
		out = append(out, msg)
	}
	if f.secretAt() == key {
		out = append(out, formMessage{look.LevelWarning, secretWarning})
	}
	return out
}

func (b *formBuild) messages(key string) {
	for _, msg := range b.f.messagesAt(key) {
		b.message(key, msg)
	}
}

// sayAt sets the message of the part key, "" for one that concerns no part.
func (f *snippetForm) sayAt(key string, level look.Level, text string) {
	if f.msgs == nil {
		f.msgs = map[string]formMessage{}
	}
	f.msgs[key] = formMessage{level, text}
}

// require says at the part key that value is missing.
func (f *snippetForm) require(key, value, missing string) {
	if value == "" {
		f.sayAt(key, look.LevelWarning, missing)
	}
}

// jump gives the keyboard to the first part that has a message and scrolls it into view.
func (f *snippetForm) jump(m *Model) {
	for _, key := range []string{partName, partFile, partText, partArgs} {
		if len(f.messagesAt(key)) > 0 {
			f.focus, f.follow = key, true
			break
		}
	}
	m.relayout()
}

// settle drops the messages of the fields that no longer hold what they held before, and the one that concerns none.
func (f *snippetForm) settle(m *Model, before snippetValues) {
	now := f.values()
	delete(f.msgs, "")
	kind, in := now.kind != before.kind, now.in != before.in
	for key, changed := range map[string]bool{
		partName: in || now.name != before.name,
		partText: kind || now.text != before.text,
		partFile: in || now.file != before.file,
		partArgs: kind || now.args != before.args,
	} {
		if changed {
			delete(f.msgs, key)
		}
	}
	m.relayout()
}
