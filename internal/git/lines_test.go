package git_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/git"
)

func diffOf(t *testing.T, root string, c git.Change, staged bool) git.Diff {
	t.Helper()
	d, err := git.Compare(t.Context(), root, c, staged)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func inIndex(t *testing.T, root, name string) string {
	t.Helper()
	if gitIn(t, root, "ls-files", "--", ":(literal)"+name) == "" {
		return "nothing"
	}
	return gitIn(t, root, "cat-file", "blob", ":"+name)
}

func content(t *testing.T, root, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// choose picks the lines of d that choice wants.
func choose(d git.Diff, choice func(git.Line) bool) git.Pick {
	pick := git.Pick{}
	for i, h := range d.Hunks {
		for j, l := range h.Lines {
			if l.Sign != ' ' && choice(l) {
				pick[[2]int{i, j}] = true
			}
		}
	}
	return pick
}

func all(git.Line) bool { return true }

// want is the text that one side of a diff becomes with the picked lines of the other.
func want(before string, d git.Diff, pick git.Pick, back bool) string {
	lines := strings.SplitAfter(before, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var out []string
	at := 0
	for i, h := range d.Hunks {
		start, n := h.OldStart, h.OldLines
		if back {
			start, n = h.NewStart, h.NewLines
		}
		if n > 0 {
			start--
		}
		out = append(out, lines[at:start]...)
		at = start + n
		for j, l := range h.Lines {
			here := l.Sign == ' ' || (l.Sign == '-') != back
			if here == (l.Sign == ' ' || !pick[[2]int{i, j}]) {
				text := l.Text
				if !l.NoBreak {
					text += "\n"
				}
				out = append(out, text)
			}
		}
	}
	out = append(out, lines[at:]...)
	for i := range len(out) - 1 {
		if !strings.HasSuffix(out[i], "\n") {
			out[i] += "\n"
		}
	}
	return strings.Join(out, "")
}

// scramble changes some of the lines, and how they end.
func scramble(random *rand.Rand, from []string) (string, []string) {
	var out []string
	for _, l := range from {
		switch random.IntN(6) {
		case 0:
		case 1:
			out = append(out, l, fmt.Sprint("new ", random.IntN(5)))
		case 2:
			out = append(out, fmt.Sprint("other ", random.IntN(5)))
		default:
			out = append(out, l)
		}
	}
	end := []string{"\n", "\r\n"}[random.IntN(2)]
	all := strings.Join(out, end)
	if len(out) > 0 && random.IntN(3) > 0 {
		all += end
	}
	return all, out
}

// TestMoveLinesAtRandom stages and takes back random lines of random files, then the rest.
func TestMoveLinesAtRandom(t *testing.T) {
	root := newRepo(t)
	putAll(t, root, map[string]string{"other": "1\n"})
	commit(t, root, "first")
	random := rand.New(rand.NewPCG(1, 2))
	name := "dir/ü \"x\"\\\t.txt"
	if runtime.GOOS == "windows" {
		name = "dir/ü x.txt" // Windows allows neither a quote nor a backslash nor a tab in a name
	}
	for round := range 25 {
		base := make([]string, random.IntN(25))
		for i := range base {
			base[i] = fmt.Sprint("line ", random.IntN(8))
		}
		old, lines := scramble(random, base)
		now, _ := scramble(random, lines)
		putAll(t, root, map[string]string{name: old})
		gitIn(t, root, "add", "dir")
		gitIn(t, root, "commit", "-q", "--allow-empty", "-m", "round")
		putAll(t, root, map[string]string{name: now})
		if old == now {
			continue
		}
		if err := partly(t, random, root, name, old, now); err != nil {
			t.Fatalf("round %d, from %q to %q: %v", round, old, now, err)
		}
	}
}

// partly moves random lines of the change from old to now there and back, and then the rest.
func partly(t *testing.T, random *rand.Rand, root, name, old, now string) error {
	half := func(git.Line) bool { return random.IntN(2) == 0 }
	index := old
	for _, step := range []struct {
		back   bool
		choice func(git.Line) bool
	}{{false, half}, {true, half}, {false, all}} {
		if step.back && index == old || !step.back && index == now {
			continue
		}
		c := find(t, root, name)
		d := diffOf(t, root, c, step.back)
		pick := choose(d, step.choice)
		next := want(index, d, pick, step.back)
		if err := git.MoveLines(t.Context(), root, c, step.back, d, pick); err != nil {
			return fmt.Errorf("%v, back %v: %w", pick, step.back, err)
		}
		if index = inIndex(t, root, name); index != next {
			return fmt.Errorf("%v, back %v: the index holds %q, want %q", pick, step.back, index, next)
		}
	}
	if index != now || content(t, root, name) != now {
		return fmt.Errorf("in the end the index holds %q and the working tree %q", index, content(t, root, name))
	}
	return nil
}

func TestMoveLinesOfNewAndDeletedFiles(t *testing.T) {
	root := newRepo(t)
	putAll(t, root, map[string]string{"gone": "1\n2\n3\n"})
	commit(t, root, "first")
	if err := os.Remove(filepath.Join(root, "gone")); err != nil {
		t.Fatal(err)
	}
	putAll(t, root, map[string]string{"-new file": "a\nb\nc"})
	if err := os.Chmod(filepath.Join(root, "-new file"), 0o755); err != nil {
		t.Fatal(err)
	}
	is := func(text string) func(git.Line) bool {
		return func(l git.Line) bool { return strings.Contains(text, l.Text) }
	}
	for _, step := range []struct {
		name   string
		staged bool
		lines  string
		want   string
	}{{"-new file", false, "b", "b\n"}, {"-new file", false, "ac", "a\nb\nc"}, {"-new file", true, "c", "a\nb\n"}, {"-new file", true, "ab", "nothing"},
		{"gone", false, "13", "2\n"}, {"gone", false, "2", "nothing"}, {"gone", true, "2", "2\n"}, {"gone", true, "13", "1\n2\n3\n"}} {
		c := find(t, root, step.name)
		d := diffOf(t, root, c, step.staged)
		if err := git.MoveLines(t.Context(), root, c, step.staged, d, choose(d, is(step.lines))); err != nil {
			t.Fatalf("%+v: %v", step, err)
		}
		if got := inIndex(t, root, step.name); got != step.want {
			t.Fatalf("%+v: the index holds %q", step, got)
		}
		if step.want == "b\n" && runtime.GOOS != "windows" && !strings.HasPrefix(gitIn(t, root, "ls-files", "--stage", "--", step.name), "100755 ") {
			t.Error("the new file lost its mode")
		}
	}
}

func TestMoveLinesWithConvertedLineBreaks(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "config", "core.autocrlf", "true")
	putAll(t, root, map[string]string{"file": "1\r\n2\r\n3\r\n"})
	commit(t, root, "first")
	putAll(t, root, map[string]string{"file": "0\r\n1\r\n2\r\n3\r\n4\r\n", "new": "1\r\n2\r\n"})
	for name, want := range map[string]string{"file": "1\n2\n3\n4\n", "new": "2\n"} {
		c := find(t, root, name)
		d := diffOf(t, root, c, false)
		pick := choose(d, func(l git.Line) bool {
			return strings.HasPrefix(l.Text, "4") || name == "new" && strings.HasPrefix(l.Text, "2")
		})
		if err := git.MoveLines(t.Context(), root, c, false, d, pick); err != nil {
			t.Fatal(err)
		}
		if got := inIndex(t, root, name); got != want {
			t.Errorf("the index holds %q for %s, want %q", got, name, want)
		}
	}
}

func TestMoveLinesRefuses(t *testing.T) {
	root := newRepo(t)
	putAll(t, root, map[string]string{"file": "1\n", "bin": "\x00", ".gitattributes": "*.big filter=big\n", "a.big": "1\n"})
	commit(t, root, "first")
	putAll(t, root, map[string]string{"file": "2\n", "bin": "\x00\x00", "a.big": "2\n"})
	gitIn(t, root, "config", "filter.big.clean", "tr 2 3")
	move := func(name string, d git.Diff) error {
		return git.MoveLines(t.Context(), root, find(t, root, name), false, d, choose(d, all))
	}
	for name, why := range map[string]error{"bin": git.ErrNoLines, "a.big": git.ErrFiltered} {
		if err := move(name, diffOf(t, root, find(t, root, name), false)); !errors.Is(err, why) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	d := diffOf(t, root, find(t, root, "file"), false)
	putAll(t, root, map[string]string{"file": "3\n"})
	if err := move("file", d); !errors.Is(err, git.ErrStale) {
		t.Errorf("got %v", err)
	}
	if got := inIndex(t, root, "file"); got != "1\n" {
		t.Errorf("the index holds %q", got)
	}
}

func TestMoveLinesOfARenamedFile(t *testing.T) {
	root := newRepo(t)
	putAll(t, root, map[string]string{"old": "1\n2\n3\n4\n5\n6\n7\n8\n9\n"})
	commit(t, root, "first")
	gitIn(t, root, "mv", "old", "new")
	putAll(t, root, map[string]string{"new": "0\n1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"})
	gitIn(t, root, "add", ".")
	c := find(t, root, "new")
	if c.Index != git.Renamed {
		t.Fatalf("got %+v", c)
	}
	d := diffOf(t, root, c, true)
	if err := git.MoveLines(t.Context(), root, c, true, d, choose(d, func(l git.Line) bool { return l.Text == "0" })); err != nil {
		t.Fatal(err)
	}
	if got := inIndex(t, root, "new"); got != "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n" || inIndex(t, root, "old") != "nothing" {
		t.Errorf("the index holds %q", got)
	}
}
