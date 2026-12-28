package sentinel

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	// TestsRulebook is the rulebook Crew brings along, which sends test runs somewhere else.
	TestsRulebook = "crew-tests-elsewhere"
	// DefaultHint is what an agent reads until the user says otherwise.
	DefaultHint = "Tests run here with Qatlas Argus: qargus test run <project> <recipe>. " +
		"If the project is not registered there, ask the user instead of testing locally."
	// MaxHint is the longest reason cc-safety-net takes, counted as JavaScript counts.
	MaxHint = 256

	rulesDir     = "rules"
	rulesFile    = "rule.json"
	rulebookFile = "rulebook.json"
	writtenFile  = "written-rulebook"
	copyName     = "tests-elsewhere"
	// maxRulebooks is the most cc-safety-net takes; with one more it drops them all.
	maxRulebooks = 64
	maxRulebook  = 1 << 20
)

//go:embed tests-elsewhere.json
var testsRulebook []byte

// rulebookName is what cc-safety-net takes as a name. Another one in rule.json would drop every rulebook.
var rulebookName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,63}$`)

// Rulebook is one rulebook. Problem says why cc-safety-net does not take it, or why that is unknown.
type Rulebook struct {
	Name, Path, Problem string
	Note                string // what to know about a valid one
	On                  bool
}

// Rules are the rules on top of the built-in protection.
type Rules struct {
	Hint  string
	Tests Rulebook
	Own   []Rulebook
	// Problem says that rule.json cannot be used, then none of the rulebooks is active.
	Problem string
}

// ReadRules returns the rulebooks. Each one that exists is tried with cc-safety-net itself.
func ReadRules(ctx context.Context, l store.Layout) Rules {
	var r Rules
	dir, err := filepath.Abs(l.Sentinel()) // reading creates nothing
	if err != nil {
		r.Problem = err.Error()
		return r
	}
	s, err := readSaved(dir)
	if err != nil {
		r.Problem = err.Error()
	} else {
		syncTests(dir, s.hint())
	}
	r.Hint = s.hint()
	_, on, err := readRuleList(dir)
	if err != nil {
		r.Problem = err.Error()
	}
	r.Tests = Rulebook{Name: TestsRulebook, Path: rulebookPath(dir, TestsRulebook), On: slices.Contains(on, TestsRulebook)}
	if b, err := os.ReadFile(r.Tests.Path); !errors.Is(err, fs.ErrNotExist) {
		if err == nil && !written(dir, b) {
			r.Tests.Note = "This file was changed by hand: Crew leaves it as it is, and the hint does not apply."
		}
		r.Tests.Problem = problem(ctx, l, dir, TestsRulebook)
	} else if r.Tests.On {
		r.Tests.Problem = "the rulebook is missing, switch it off and on again"
	}

	names := slices.Clone(on)
	entries, _ := os.ReadDir(filepath.Join(dir, rulesDir))
	for _, e := range entries {
		if e.IsDir() || e.Type()&fs.ModeSymlink != 0 {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		// A name with a slash is a source from GitHub that the user added with cc-safety-net.
		if name == TestsRulebook || strings.Contains(name, "/") {
			continue
		}
		r.Own = append(r.Own, Rulebook{Name: name, Path: rulebookPath(dir, name), On: slices.Contains(on, name),
			Problem: problem(ctx, l, dir, name)})
	}
	return r
}

// SetRule switches one rulebook. Only a valid one is switched on.
func SetRule(ctx context.Context, l store.Layout, name string, on bool) (Rulebook, error) {
	b := Rulebook{Name: name, On: on}
	dir, err := ownDir(l)
	if err != nil {
		return b, err
	}
	b.Path = rulebookPath(dir, name)
	doc, names, err := readRuleList(dir)
	if err != nil {
		return b, err
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n == name })
	if on {
		if name == TestsRulebook {
			s, err := readSaved(dir)
			if err != nil {
				return b, err
			}
			if err := writeTests(dir, s.hint()); err != nil {
				return b, err
			}
		}
		if p := problem(ctx, l, dir, name); p != "" {
			return b, fmt.Errorf("rulebook %q cannot be switched on: %s", name, p)
		}
		if len(names) >= maxRulebooks {
			return b, fmt.Errorf("no more than %d rulebooks can be on", maxRulebooks)
		}
		names = append(names, name)
	}
	if doc["version"] == nil {
		doc["version"] = json.RawMessage("1")
	}
	list, err := json.Marshal(append([]string{}, names...))
	if err != nil {
		return b, err
	}
	doc["rules"] = list
	out, err := marshal(doc)
	if err == nil {
		err = os.MkdirAll(filepath.Join(dir, rulesDir), 0o700)
	}
	if err == nil {
		err = writeFile(filepath.Join(dir, rulesDir, rulesFile), out)
	}
	return b, err
}

// SetHint changes what the agent reads when a test run is refused; an empty text brings back the default.
func SetHint(l store.Layout, text string) (string, error) {
	text = strings.TrimSpace(text)
	if n := len(utf16.Encode([]rune(text))); n > MaxHint {
		return "", fmt.Errorf("the hint has %d characters, at most %d are possible", n, MaxHint)
	}
	dir, err := ownDir(l)
	if err != nil {
		return "", err
	}
	s, err := readSaved(dir)
	if err != nil {
		return "", err
	}
	s.Hint = text
	if text == DefaultHint {
		s.Hint = ""
	}
	if err := writeSaved(dir, s); err != nil {
		return "", err
	}
	syncTests(dir, s.hint())
	return s.hint(), nil
}

// CopyTests makes a copy of the rulebook of Crew that belongs to the user, switched off. It never replaces a file.
func CopyTests(l store.Layout) (Rulebook, error) {
	var b Rulebook
	dir, err := ownDir(l)
	if err != nil {
		return b, err
	}
	s, err := readSaved(dir)
	if err != nil {
		return b, err
	}
	if err := os.MkdirAll(filepath.Join(dir, rulesDir), 0o700); err != nil {
		return b, err
	}
	b.Name = copyName
	for i := 2; ; i++ {
		err := os.Mkdir(filepath.Join(dir, rulesDir, b.Name), 0o700)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) {
			return b, err
		}
		b.Name = fmt.Sprintf("%s-%d", copyName, i)
	}
	b.Path = rulebookPath(dir, b.Name)
	content, err := testsContent(b.Name, s.hint())
	if err != nil {
		return b, err
	}
	return b, writeFile(b.Path, content)
}

func rulebookPath(dir, name string) string {
	return filepath.Join(dir, rulesDir, name, rulebookFile)
}

// readRuleList returns rule.json and the rulebooks it switches on. Other fields of the user are kept.
func readRuleList(dir string) (map[string]json.RawMessage, []string, error) {
	doc := map[string]json.RawMessage{}
	b, err := os.ReadFile(filepath.Join(dir, rulesDir, rulesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return doc, nil, nil
	}
	var names []string
	if err == nil {
		err = json.Unmarshal(b, &doc)
	}
	if err == nil && doc["rules"] != nil {
		err = json.Unmarshal(doc["rules"], &names)
	}
	if err == nil && string(doc["version"]) != "1" {
		err = errors.New("its version is not 1")
	}
	if err != nil || doc == nil {
		return nil, nil, fmt.Errorf("%s cannot be used, no rulebook is active: %v", filepath.Join(dir, rulesDir, rulesFile), err)
	}
	return doc, names, nil
}

// testsContent is the rulebook of Crew under this name and with this hint.
func testsContent(name, hint string) ([]byte, error) {
	var book map[string]any
	if err := json.Unmarshal(testsRulebook, &book); err != nil {
		return nil, err
	}
	book["name"] = name
	if name != TestsRulebook {
		book["author"] = "you"
	}
	rules, _ := book["rules"].([]any)
	for _, r := range rules {
		if rule, ok := r.(map[string]any); ok {
			rule["reason"] = hint
		}
	}
	return marshal(book)
}

func marshal(v any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false) // the hint stays readable in the file
	enc.SetIndent("", "  ")
	err := enc.Encode(v)
	return out.Bytes(), err
}

func sum(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// written reports whether Crew wrote this content.
func written(dir string, content []byte) bool {
	b, err := os.ReadFile(filepath.Join(dir, writtenFile))
	return err == nil && slices.Contains(strings.Fields(string(b)), sum(content))
}

// writeTests puts the rulebook of Crew in place. A file that someone else wrote or changed stays.
func writeTests(dir, hint string) error {
	content, err := testsContent(TestsRulebook, hint)
	if err != nil {
		return err
	}
	path := rulebookPath(dir, TestsRulebook)
	old, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case !bytes.Equal(old, content) && !written(dir, old):
		return nil
	}
	// Both sums are noted first, so that a write that breaks off leaves a file Crew still knows.
	note := []byte(sum(content) + "\n")
	if old != nil && !bytes.Equal(old, content) {
		note = append(note, sum(old)+"\n"...)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(dir, writtenFile), note); err != nil {
		return err
	}
	return writeFile(path, content)
}

// syncTests brings a rulebook of Crew that is there up to date, after an update of Crew or a new hint. It is best
// effort: the file that stays is a valid one.
func syncTests(dir, hint string) {
	if _, err := os.Stat(rulebookPath(dir, TestsRulebook)); err == nil {
		_ = writeTests(dir, hint)
	}
}

// problem says why cc-safety-net does not take the rulebook name, "" if it does.
func problem(ctx context.Context, l store.Layout, dir, name string) string {
	if !rulebookName.MatchString(name) {
		return "the name must start with a letter and hold only letters, digits, - and _, at most 64"
	}
	path := rulebookPath(dir, name)
	folder, err := os.Lstat(filepath.Dir(path))
	var info fs.FileInfo
	if err == nil {
		info, err = os.Lstat(path)
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "there is no " + rulebookFile
	case err != nil:
		return err.Error()
	case !folder.IsDir() || !info.Mode().IsRegular():
		return "it must be a plain file in a plain folder, not a link"
	case info.Size() > maxRulebook:
		return "it is larger than 1 MiB"
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}
	p, err := tryRulebook(ctx, l, dir, name, content)
	if err != nil {
		return "it could not be checked: " + err.Error()
	}
	return p
}

// tryRulebook lets cc-safety-net load the rulebook alone, in a home of its own, and refuse a command for it: the denial
// says what it did not take. The command is only text, nothing runs it.
func tryRulebook(ctx context.Context, l store.Layout, dir, name string, content []byte) (string, error) {
	program, err := install(dir)
	if err != nil {
		return "", err
	}
	home, err := os.MkdirTemp(dir, ".probe-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(home)
	list, err := json.Marshal(map[string]any{"version": 1, "rules": []string{name}})
	if err == nil {
		err = os.MkdirAll(filepath.Dir(rulebookPath(home, name)), 0o700)
	}
	if err == nil {
		err = writeFile(filepath.Join(home, rulesDir, rulesFile), list)
	}
	if err == nil {
		err = writeFile(rulebookPath(home, name), content)
	}
	if err != nil {
		return "", err
	}
	input, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse", "cwd": home, "tool_name": "Bash",
		"tool_input": map[string]string{"command": "git reset --hard"},
	})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, hookDeadline)
	defer cancel()
	h := hosts["claude"]
	out, err := tryNodes(ctx, h, dir, lookNode(l), bytes.NewReader(input), checkEnv(home),
		filepath.Join(program, gateFile), "hook", h.flag)
	if err != nil {
		return "", err
	}
	var a struct {
		Output struct {
			Reason string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out, &a); err != nil {
		return "", errors.New("the check gave no answer")
	}
	_, warning, found := strings.Cut(a.Output.Reason, "\nConfig warning: ")
	if !found {
		return "", nil
	}
	warning, _, _ = strings.Cut(warning, "\n")
	warning, _, _ = strings.Cut(warning, " Those rule sources")
	warning = strings.ReplaceAll(warning, home, dir)
	return strings.TrimSuffix(strings.TrimSuffix(warning, "."), "; fix that file"), nil
}
