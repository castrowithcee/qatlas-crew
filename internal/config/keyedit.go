package config

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"go.yaml.in/yaml/v3"
)

// KeyTakenError says that a key has holders, so nothing was written.
type KeyTakenError struct{ Check KeyCheck }

func (e *KeyTakenError) Error() string {
	var by []string
	for _, h := range e.Check.Holders {
		by = append(by, h.Name)
	}
	return fmt.Sprintf("%q is used by %s", e.Check.Spec, strings.Join(by, ", "))
}

// AddKey gives target the key spec and writes the file once. The prompt editor
// has one key, which spec replaces. If others hold the key, take moves it from
// them to target; without it the result is a *KeyTakenError. All errors leave
// the file as it was, ErrChanged among them.
func (f File) AddKey(target, spec string, take bool) error {
	if f.Blocked != "" {
		return errors.New(f.Blocked)
	}
	check := f.Config.CheckKey(target, spec)
	switch {
	case check.Invalid != "":
		return fmt.Errorf("%q %s", spec, check.Invalid)
	case check.Present:
		return nil
	}
	e := f.edit()
	if err := e.free(check, take); err != nil {
		return err
	}
	if target == TargetPrompt {
		e.setTop(TargetPrompt, check.Spec)
	} else {
		items := append(e.items(target), check.Spec)
		e.setEntry(target, items)
	}
	return e.save(func(c Config) bool { return slices.Contains(c.specs(target), check.Spec) })
}

// RemoveKey takes the binding spec from target.
func (f File) RemoveKey(target, spec string) error {
	if f.Blocked != "" {
		return errors.New(f.Blocked)
	}
	keys, why := readSpec(target, spec)
	if why != "" {
		return fmt.Errorf("%q %s", spec, why)
	}
	spec = specOf(keys)
	if !slices.Contains(f.Config.specs(target), spec) {
		return nil
	}
	e := f.edit()
	switch {
	case target == TargetPrompt:
		e.setTop(TargetPrompt, "")
	case target == TargetPrefix && slices.Equal(f.Config.specs(target), []string{DefaultPrefix}) && spec == DefaultPrefix:
		return errors.New("the prefix cannot be switched off")
	default:
		e.drop(target, keys)
	}
	return e.save(func(c Config) bool { return !slices.Contains(c.specs(target), spec) })
}

// ResetKey gives target its default again. If others hold a default key, take
// moves it to target; without it the result is a *KeyTakenError.
func (f File) ResetKey(target string, take bool) error {
	if f.Blocked != "" {
		return errors.New(f.Blocked)
	}
	want := Default().specs(target)
	if _, ok := actionByName(target); !ok && target != TargetPrefix && target != TargetPrompt {
		return fmt.Errorf("unknown action %q", target)
	}
	e := f.edit()
	for _, spec := range want {
		if err := e.free(f.Config.CheckKey(target, spec), take); err != nil {
			return err
		}
	}
	if target == TargetPrompt {
		e.removeTop(TargetPrompt)
	} else {
		e.setEntry(target, nil)
	}
	return e.save(func(c Config) bool { return slices.Equal(c.specs(target), want) })
}

// ResetBindings gives the prefix, the prompt editor and all actions their
// defaults. Own commands, unknown entries and comments stay. It first copies the
// file and returns where to, "" if it had nothing to change.
func (f File) ResetBindings() (backup string, err error) {
	if f.Blocked != "" {
		return "", errors.New(f.Blocked)
	}
	e := f.edit()
	for _, name := range e.entryNames() {
		if _, known := actionByName(name); known || name == TargetPrefix {
			e.setEntry(name, nil)
		}
	}
	e.removeTop(TargetPrompt)
	if e.err != nil || bytes.Equal(e.data, e.orig) {
		return "", e.err
	}
	backup = fmt.Sprintf("%s.bak-keys-%d", f.path, time.Now().UnixNano())
	if err := writeNew(backup, f.data); err != nil {
		return "", fmt.Errorf("the backup cannot be written, nothing was changed: %w", err)
	}
	return backup, e.save(func(Config) bool { return true })
}

// keyEdit collects changes to the file, which save writes at once. The first
// error stays and makes the rest do nothing.
type keyEdit struct {
	f          File
	orig, data []byte // without the byte order mark
	marked     bool
	touched    []string // names of top level settings and actions
	err        error
}

func (f File) edit() *keyEdit {
	e := &keyEdit{f: f}
	data := f.data
	if data == nil {
		data = fmt.Appendf(nil, "format: %d\n", Format)
	}
	e.data, e.marked = bytes.CutPrefix(data, byteOrderMark)
	e.orig = e.data
	return e
}

// free takes the keys of check from everything that lists them, also from
// entries that reading ignores.
func (e *keyEdit) free(check KeyCheck, take bool) error {
	if len(check.Holders) == 0 {
		return nil
	}
	if !take {
		return &KeyTakenError{check}
	}
	names := e.entryNames()
	for _, h := range check.Holders {
		if !h.Movable {
			return fmt.Errorf("%q is used by %s and cannot be moved from there", h.Spec, h.Name)
		}
		names = append(names, h.Name)
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		switch _, known := actionByName(name); {
		case name == check.keys[0].Action:
		case known || name == TargetPrefix:
			e.drop(name, check.keys)
		}
	}
	for _, top := range []string{TargetPrompt, HolderImagePaste} {
		if top != check.keys[0].Action && e.topIs(top, check.keys) {
			e.setTop(top, "")
		}
	}
	if check.keys[0].Action == TargetPrompt && check.keys[0].Key == e.f.Config.ImagePasteKey {
		e.setTop(HolderImagePaste, "")
	}
	return e.err
}

// items are the bindings of name as the file has them, with the defaults if none
// of them is usable.
func (e *keyEdit) items(name string) []string {
	var out []string
	usable := false
	for _, s := range e.entry(name) {
		if strings.TrimSpace(s) == "" {
			continue
		}
		out = append(out, s)
		if _, why := readSpec(name, s); why == "" {
			usable = true
		}
	}
	if !usable {
		if name == TargetPrefix {
			return append(out, DefaultPrefix)
		}
		a, _ := actionByName(name)
		out = append(out, a.Defaults...)
	}
	return out
}

// drop removes the bindings of name that share a key with keys.
func (e *keyEdit) drop(name string, keys []Bound) {
	had := e.items(name)
	rest := slices.DeleteFunc(slices.Clone(had), func(s string) bool {
		own, why := readSpec(name, s)
		return why == "" && overlap(own, keys, name == TargetPrefix || keys[0].Action == TargetPrefix)
	})
	if len(rest) == len(had) {
		return
	}
	a, _ := actionByName(name)
	switch {
	case len(rest) > 0:
		e.setEntry(name, rest)
	case len(a.Defaults) > 0:
		e.setEntry(name, []string{""})
	default:
		e.setEntry(name, nil)
	}
}

// overlap reports whether a and b share a key. anyWay counts a key with and
// without the prefix as the same.
func overlap(a, b []Bound, anyWay bool) bool {
	return slices.ContainsFunc(a, func(x Bound) bool {
		return slices.ContainsFunc(b, func(y Bound) bool {
			return x.Key == y.Key && (anyWay || x.Prefix == y.Prefix && x.navigate == y.navigate)
		})
	})
}

func (e *keyEdit) entryNames() (out []string) {
	if keys := e.keysNode(); keys != nil {
		for i := 0; i+1 < len(keys.Content); i += 2 {
			out = append(out, keys.Content[i].Value)
		}
	}
	return out
}

// entry is the first entry of name under keys, the one that reading takes.
func (e *keyEdit) entry(name string) (out []string) {
	keys := e.keysNode()
	if keys == nil {
		return nil
	}
	for i := 0; i+1 < len(keys.Content); i += 2 {
		if keys.Content[i].Value != name {
			continue
		}
		v := keys.Content[i+1]
		if v.Kind == yaml.ScalarNode {
			return []string{v.Value}
		}
		for _, item := range v.Content {
			out = append(out, item.Value)
		}
		break
	}
	return out
}

func (e *keyEdit) keysNode() *yaml.Node {
	v := e.top("keys")
	if v == nil || v.Kind != yaml.MappingNode {
		return nil
	}
	return v
}

// top is the value of the last top level setting of name.
func (e *keyEdit) top(name string) (out *yaml.Node) {
	root, err := rootMapping(e.data)
	if err != nil {
		e.fail(err)
		return nil
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == name {
			out = root.Content[i+1]
		}
	}
	return out
}

func (e *keyEdit) topIs(name string, keys []Bound) bool {
	v := e.top(name)
	if v == nil {
		return false
	}
	key, ok := promptKeyName(v.Value)
	return ok && slices.ContainsFunc(keys, func(k Bound) bool { return k.Key == key })
}

func (e *keyEdit) fail(err error) {
	if e.err == nil {
		e.err = err
	}
}

func (e *keyEdit) setTop(name, value string) {
	text, _, err := scalar(value)
	if err != nil || e.err != nil {
		e.fail(err)
		return
	}
	data, err := editDocument(e.data, name, text)
	if err != nil {
		e.fail(err)
		return
	}
	e.data, e.touched = data, append(e.touched, name)
}

func (e *keyEdit) removeTop(name string) {
	if e.err != nil || e.top(name) == nil {
		return
	}
	data, _, err := removeSettings(e.data, []string{name})
	if err != nil {
		e.fail(err)
		return
	}
	e.data, e.touched = data, append(e.touched, name)
}

// setEntry writes the bindings of name under keys, nil removes the entry.
func (e *keyEdit) setEntry(name string, items []string) {
	if e.err != nil {
		return
	}
	data, err := editEntry(e.data, name, items)
	if err != nil {
		e.fail(err)
		return
	}
	e.data, e.touched = data, append(e.touched, name)
}

var lineNumber = regexp.MustCompile(` on line \d+`)

// save writes the file if the changes did what done expects, brought no new
// problem and left all other settings alone.
func (e *keyEdit) save(done func(Config) bool) error {
	if e.err != nil {
		return e.err
	}
	if bytes.Equal(e.data, e.orig) {
		return nil
	}
	if e.f.data != nil {
		if err := onlyKeysChanged(e.orig, e.data, e.touched); err != nil {
			return err
		}
	}
	data := e.data
	if e.marked {
		data = append(slices.Clone(byteOrderMark), data...)
	}
	cfg, problems := Parse(e.f.name, data)
	known := func(p Problem) string { return lineNumber.ReplaceAllString(p.Msg, "") }
	for _, p := range problems {
		if !slices.ContainsFunc(e.f.Problems, func(old Problem) bool { return known(old) == known(p) }) {
			return errors.New(p.Msg)
		}
	}
	if !done(cfg) {
		return errByHand
	}
	if _, err := e.f.store.SaveIfUnchanged(data, e.f.rev); errors.Is(err, configfile.ErrConflict) {
		return ErrChanged
	} else if err != nil {
		return err
	}
	return nil
}
