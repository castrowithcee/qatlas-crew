package ui

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// What the form does for a script and for the references to scripts.

const kindScript = "script"

func scriptEntry(source string, sc snippets.StoredScript) snippetEntry {
	return newSnippetEntry(snippetlist.Entry{Source: source, ID: sc.Path, Script: &sc, Name: sc.Name, Tags: sc.Tags, OS: sc.OS})
}

// loadScript puts the file of the script e into the form, or says why it cannot
// be edited.
func (f *snippetForm) loadScript(e snippetEntry) error {
	sc := e.listed.Script
	if sc.Err != nil {
		return sc.Err
	}
	content, err := f.book.sources[e.source].ReadScript(e.ID, e.Revision)
	switch {
	case err != nil:
		return err
	case !utf8.Valid(content):
		return errors.New("the file is not text")
	case len(content) > maxPrompt:
		return fmt.Errorf("the file is larger than %d KiB", maxPrompt>>10)
	}
	text := strings.TrimRight(string(content), "\r\n")
	f.tail = string(content[len(text):])
	f.base.Command = text
	f.file, f.args = field(e.ID), field(sc.Args)
	return nil
}

// asked is the text whose {{name}}s are asked for.
func (f *snippetForm) asked() string {
	if f.kind == kindScript {
		return f.args.String()
	}
	return f.body()
}

func (f *snippetForm) setKind(kind string) {
	f.kind = kind
	f.syncVars()
}

// scriptInfo are the metadata to save: those that are there, with what was
// changed in the form.
func (f *snippetForm) scriptInfo(at string) snippets.ScriptInfo {
	var info snippets.ScriptInfo
	from := f.old
	if from == nil {
		from = f.origin
	}
	if from != nil {
		info = from.listed.Script.ScriptInfo
	}
	s := snippets.Snippet{Name: info.Name, Tags: info.Tags, OS: info.OS, Variables: info.Variables, Replaces: info.Replaces}
	if f.origin != nil {
		s.Replaces = f.base.Replaces
	}
	f.apply(&s)
	// A name that is the one of the file follows the file.
	if f.old != nil && s.Name == path.Base(f.old.ID) {
		s.Name = path.Base(at)
	}
	info.Name, info.Tags, info.OS, info.Variables, info.Replaces = s.Name, s.Tags, s.OS, s.Variables, s.Replaces
	if from == nil || f.args.String() != f.start.args {
		info.Args = strings.TrimSpace(f.args.String())
	}
	return info
}

func (f *snippetForm) saveScript(m *Model) {
	at := strings.TrimSpace(f.file.String())
	info := f.scriptInfo(at)
	f.require(partName, info.Name, "Give the script a name.")
	f.require(partFile, at, "Name the file in your scripts folder, such as backup/db.sh.")
	if at != "" && !filepath.IsLocal(at) {
		f.sayAt(partFile, look.LevelWarning, "Use a path inside your scripts folder, such as backup/db.sh.")
	}
	f.require(partText, strings.TrimSpace(f.body()), "Write the script.")
	if len(f.msgs) == 0 {
		if _, err := info.Needs(); err != nil {
			f.sayAt(partArgs, look.LevelWarning, "Change the arguments: "+err.Error())
		}
	}
	if len(f.msgs) > 0 || f.warnOnce(f.body()+"\n"+info.Args) {
		f.jump(m)
		return
	}
	saved, err := f.writeScript(at, info)
	f.wrote(m, saved, err)
}

// writeScript adds the script, or renames the one that is edited and writes what
// of it was changed.
func (f *snippetForm) writeScript(at string, info snippets.ScriptInfo) (snippetEntry, error) {
	content := []byte(f.body() + f.tail)
	if f.old == nil {
		to := f.book.sources[f.in]
		var stored snippets.StoredScript
		var err error
		if o := f.origin; o != nil && f.book.sources[o.source] != nil {
			stored, err = to.AddScriptVersion(f.book.sources[o.source], o.ID, o.Revision, at, content, info)
		} else {
			stored, err = to.AddScript(at, content, info)
		}
		return scriptEntry(f.in, stored), err
	}
	source, from := f.old.source, f.book.sources[f.old.source]
	// Each step starts from what the one before wrote, also at the next save.
	step := func(stored snippets.StoredScript, err error) error {
		if err == nil {
			e := scriptEntry(source, stored)
			f.old = &e
		}
		return err
	}
	if at != f.old.ID {
		if err := step(from.RenameScript(f.old.ID, f.old.Revision, at)); err != nil {
			return snippetEntry{}, err
		}
	}
	if f.body() != f.start.text {
		if err := step(from.WriteScript(f.old.ID, f.old.Revision, content)); err != nil {
			return snippetEntry{}, err
		}
	}
	err := step(from.ChangeScript(f.old.ID, f.old.Revision, info))
	return *f.old, err
}

// missing are the scripts that the text refers to and the source it is saved in
// does not have, and those it has.
func (f *snippetForm) missing() (lost, there []string) {
	s, ok := f.book.source(f.in)
	if f.kind == kindScript || !ok && f.book.sources[f.in] == nil {
		return nil, nil
	}
	for _, sc := range s.Contents.Scripts {
		there = append(there, sc.Path)
	}
	return s.Contents.MissingScripts(f.reference()), there
}

// reference is the text as a snippet, for the references in it.
func (f *snippetForm) reference() snippets.Snippet {
	sn := f.base
	sn.Command, sn.Kind = f.body(), ""
	if f.kind == snippets.KindText {
		sn.Kind, sn.Shell = f.kind, ""
	}
	return fitted(sn, f.book.program)
}

// relink points every reference to from to the script to.
func (f *snippetForm) relink(from, to string) {
	next, err := f.reference().WithScript(from, to)
	if err == nil {
		err = f.text.Load(next.Command)
	}
	if err != nil {
		f.sayAt(partText, look.LevelCritical, "The script could not be chosen: "+err.Error())
		return
	}
	f.base.Translations = next.Translations
}

// lost asks for each missing script which one it is now.
func (b *formBuild) lost() {
	f := b.f
	lost, there := f.missing()
	for i, from := range lost {
		ask := "There is no scripts/" + clean(from, false) + " any more. Which one is it now?"
		b.message(partText, formMessage{look.LevelWarning, ask})
		var chips []formChip
		for j, to := range there {
			label := b.m.method.Truncate(clean(to, false), max(b.width-4, 1), "…")
			chips = append(chips, pick(fmt.Sprintf("relink:%d:%d", i, j), label, false, func() { f.relink(from, to) }))
		}
		if len(chips) > 0 {
			b.chips(chips)
			b.y++
		} else {
			b.line(span{"No scripts here yet", look.Current().Quiet})
		}
	}
}

// kinds are those that the form can change to: a script and a snippet are
// different files.
func (f *snippetForm) kinds() [][2]string {
	all := [][2]string{{snippets.KindCommand, "Command"}, {snippets.KindText, "Text"}, {kindScript, "Script"}}
	switch {
	case f.old == nil && f.origin == nil:
		return all
	case f.kind == kindScript:
		return all[2:]
	}
	return slices.Clip(all[:2])
}

// argsField is where the arguments of a script are written.
func (b *formBuild) argsField() {
	f := b.f
	if f.kind != kindScript {
		return
	}
	b.label("Arguments")
	b.input(partArgs, &f.args, 0, b.width, fieldRows, "{{name}} {{days}}")
	b.y += fieldRows
	b.messages(partArgs)
}

func (b *formBuild) fileField() {
	f := b.f
	if f.kind != kindScript {
		return
	}
	b.label("File in your scripts folder")
	b.input(partFile, &f.file, 0, b.width, fieldRows, "backup/db.sh")
	b.y += fieldRows
	b.messages(partFile)
}
