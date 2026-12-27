package ui

import (
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

// What the form of a snippet keeps about its {{name}}s and tags.

var placeholderMark = regexp.MustCompile(`\{\{([\w-]+)\}\}`)

// placeholderNames are the names that stand in {{ }} in text, each once, in
// the order of their first use.
func placeholderNames(text string) []string {
	var out []string
	for _, match := range placeholderMark.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(out, match[1]) {
			out = append(out, match[1])
		}
	}
	return out
}

// snippetVar are the fields about one {{name}}. They stay while its name is
// out of the text, until the form is saved.
type snippetVar struct {
	comment, preset, choices renaming
	start                    [3]string // as they were opened
	// asked says that the name has stood in the text. An entry that the
	// form never showed stays in the file.
	asked bool
}

func newSnippetVar(v snippets.Variable) *snippetVar {
	out := &snippetVar{comment: field(v.Comment), preset: field(v.Default), choices: field(strings.Join(v.Choices, ", "))}
	out.start = out.values()
	return out
}

func (v *snippetVar) values() [3]string {
	return [3]string{v.comment.String(), v.preset.String(), v.choices.String()}
}

func (v *snippetVar) variable() snippets.Variable {
	out := snippets.Variable{Comment: strings.TrimSpace(v.comment.String()), Default: v.preset.String()}
	for _, c := range strings.Split(v.choices.String(), ",") {
		if c = strings.TrimSpace(c); c != "" {
			out.Choices = append(out.Choices, c)
		}
	}
	return out
}

func (f *snippetForm) loadVars() {
	f.vars = map[string]*snippetVar{}
	for name, v := range f.base.Variables {
		f.vars[name] = newSnippetVar(v)
	}
	f.syncVars()
}

// syncVars gives every {{name}} of the text its fields.
func (f *snippetForm) syncVars() {
	for _, name := range placeholderNames(f.asked()) {
		if f.vars[name] == nil {
			f.vars[name] = newSnippetVar(snippets.Variable{})
		}
		f.vars[name].asked = true
	}
}

func (f *snippetForm) varsModified() bool {
	for _, v := range f.vars {
		if v.values() != v.start {
			return true
		}
	}
	return false
}

// commitTags makes chips of what is typed before a comma, and of the rest too
// if all is set.
func (f *snippetForm) commitTags(all bool) {
	parts := strings.Split(f.tag.String(), ",")
	if !all && len(parts) == 1 {
		return
	}
	rest := ""
	if !all {
		rest, parts = strings.TrimLeft(parts[len(parts)-1], " "), parts[:len(parts)-1]
	}
	for _, p := range parts {
		f.addTag(p)
	}
	f.tag = field(rest)
}

func (f *snippetForm) addTag(tag string) {
	if tag = strings.TrimSpace(clean(tag, false)); tag != "" && !slices.Contains(f.tags, tag) {
		f.tags = append(f.tags, tag)
	}
}

// suggestions are the tags of the collection that start with what is typed.
func (f *snippetForm) suggestions(most int) []string {
	typed := strings.ToLower(strings.TrimSpace(f.tag.String()))
	var out []string
	for _, e := range f.book.all {
		for _, tag := range e.Tags {
			if strings.HasPrefix(strings.ToLower(tag), typed) && !slices.Contains(f.tags, tag) && !slices.Contains(out, tag) {
				out = append(out, tag)
			}
		}
	}
	slices.Sort(out)
	return out[:min(len(out), most)]
}
