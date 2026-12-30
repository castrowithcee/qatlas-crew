package promptedit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// recorded returns the screen of a file in testdata, which shows ESC as ␛.
func recorded(t *testing.T, name string) vt.Screen {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return screenOf(t, 40, 24, strings.NewReplacer("␛", "\x1b", "\n", "\r\n").Replace(string(raw)))
}

func screenOf(t *testing.T, cols, rows uint16, output string) vt.Screen {
	t.Helper()
	emu, err := vt.New(cols, rows)
	if err != nil {
		t.Fatal(err)
	}
	defer emu.Close()
	emu.Write([]byte(output))
	s, err := emu.Screen()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRecordedScreens(t *testing.T) {
	for name, want := range map[string]struct {
		text         string
		above, below int
		unsure       int
		err          error
	}{
		"plain":           {text: "one\ntwo"},
		"scrolled":        {text: "middle", above: 12, below: 3},
		"empty":           {},
		"hint_faint":      {},
		"hint_gray":       {},
		"hint_after_text": {text: "/exa"},
		"shell":           {text: "make"},
		"shell_empty":     {},
		"wrapped": {
			text:   "Grüße an die Welt und an alle anderen darin 👩\u200d👩\u200d👧 日本語\n\n```go\n    x := \"ä\"\n```",
			unsure: 1,
		},
		"rule_in_text":             {text: "above\n────────────────────\nbelow"},
		"folded":                   {err: ErrFolded},
		"folded_wrapped":           {err: ErrFolded},
		"image":                    {err: ErrFolded},
		"truncated":                {err: ErrFolded},
		"question":                 {err: ErrQuestion},
		"question_below_old_field": {err: ErrQuestion},
		"picker":                   {err: ErrQuestion},
		"menu_commands":            {err: ErrMenu},
		"menu_commands_above":      {err: ErrMenu},
		"menu_files":               {err: ErrMenu},
		"path_no_menu":             {text: "/help me"},
		"output_only":              {err: ErrNoField},
		"output_between_rules":     {err: ErrNoField},
	} {
		t.Run(name, func(t *testing.T) {
			f, err := parse(recorded(t, name), Claude)
			switch {
			case err == nil && f.folded():
				err = ErrFolded
			case err == nil && f.menu:
				err = ErrMenu
			}
			if err != want.err {
				t.Fatalf("error %v, want %v", err, want.err)
			}
			if err != nil {
				return
			}
			text, unsure := unwrap(f.rows, f.columns)
			if text != want.text || f.above != want.above || f.below != want.below || unsure != want.unsure {
				t.Errorf("%q, %d above, %d below, %d unsure, want %+v", text, f.above, f.below, unsure, want)
			}
			if shell := strings.HasPrefix(name, "shell"); (f.mark == shellMark) != shell ||
				f.empty() != (want.text == "" && !shell) {
				t.Errorf("mark %q, empty %v", f.mark, f.empty())
			}
		})
	}
}

// rowsOf makes rows of plain text.
func rowsOf(t *testing.T, lines ...string) (rows []row) {
	t.Helper()
	for _, l := range lines {
		rows = append(rows, readRow(screenOf(t, 80, 2, l).Lines[0]))
	}
	return rows
}

func TestUnwrap(t *testing.T) {
	for _, tc := range []struct {
		rows   []string
		want   string
		unsure int
	}{
		{[]string{"eins zwei", "drei", "", "x"}, "eins zwei drei\n\nx", 1},
		{[]string{"kurz", "neu"}, "kurz\nneu", 0},
		{[]string{"aaaaaaaaaa", "aaaaa"}, "aaaaaaaaaaaaaaa", 1},
		{[]string{"eins", "bbbbbbbbbb", "b"}, "eins bbbbbbbbbbb", 2},
		{[]string{"aaaa bbbbb", "  indented"}, "aaaa bbbbb\n  indented", 0},
		{[]string{"日本語日本", "語"}, "日本語日本語", 1},
		{[]string{"x日本語日", "語"}, "x日本語日語", 1}, // a wide character does not fit in the last column
		{[]string{"aaaa bbbbb", "ccc"}, "aaaa bbbbb ccc", 1},
	} {
		if got, unsure := unwrap(rowsOf(t, tc.rows...), 10); got != tc.want || unsure != tc.unsure {
			t.Errorf("%q: %q with %d unsure, want %q with %d", tc.rows, got, unsure, tc.want, tc.unsure)
		}
	}
}

func TestShows(t *testing.T) {
	for _, tc := range []struct {
		text    string
		columns int
		want    bool
		rows    []string
	}{
		{"eins zwei drei", 10, true, []string{"eins zwei", "drei"}},
		{"eins zwei\ndrei", 10, true, []string{"eins zwei", "drei"}}, // the exact text decides
		{"eins drei", 10, false, []string{"eins", "drei"}},           // the agent had no reason to wrap
		{"eins\ndrei", 10, true, []string{"eins", "drei"}},
		{"eins\n\ndrei", 10, false, []string{"eins", "drei"}},
		{"eins  \ndrei \t", 10, true, []string{"eins", "drei"}},
		{"eins", 10, false, []string{"eins", "drei"}},
		{"eins drei vier", 10, false, []string{"eins drei"}},
		{"\tx\ty", 10, true, []string{"    x  y"}},
		{"u\u0308ber ❤\ufe0f", 10, true, []string{"über ❤"}},
		{"uber", 10, false, []string{"über"}},
		{"über", 10, false, []string{"uber"}},
		{"", 10, true, []string{""}},
		{"a\n", 10, true, []string{"a", ""}},
		{"a", 10, false, []string{"a", ""}},
	} {
		if got := shows(rowsOf(t, tc.rows...), tc.text, tc.columns); got != tc.want {
			t.Errorf("%q as %q in %d columns: %v", tc.text, tc.rows, tc.columns, got)
		}
	}
}

// Codex shows an empty row below a line that fills its last row.
func TestSpareRows(t *testing.T) {
	const full = "aaaa bbbbb"
	for _, tc := range []struct {
		text           string
		rows           []string
		shown, arrived bool
	}{
		{full, []string{full, ""}, true, true},
		{full + "\n", []string{full, "", ""}, true, true},
		{full + "\n", []string{full, ""}, false, true}, // it may have left out its own
		{full, []string{full, "", ""}, false, false},
		{full + "\nx", []string{full, "", "x"}, true, true},
		{full + "\n\nx", []string{full, "", "x"}, false, false},
		{full + " x", []string{full, "x"}, true, true},
		{"aaaa bbbb ", []string{"aaaa bbbb", ""}, true, true}, // a blank fills the row
		{"aaaa bbbb", []string{"aaaa bbbb", ""}, false, false},
		{"aaaa bbbb\n", []string{"aaaa bbbb"}, false, false},
	} {
		rows := rowsOf(t, tc.rows...)
		for i := range rows {
			rows[i].codex = true
		}
		if got := shows(rows, tc.text, 10); got != tc.shown {
			t.Errorf("%q as %q shown: %v", tc.text, tc.rows, got)
		}
		if got := arrived(rows, tc.text, 10); got != tc.arrived {
			t.Errorf("%q as %q arrived: %v", tc.text, tc.rows, got)
		}
	}
	if !arrived(rowsOf(t, "eins", "drei"), "eins drei", 10) {
		t.Error("a row that ends early is refused")
	}
}

// A field read at one width is compared with one read at another.
func TestMatches(t *testing.T) {
	for _, tc := range []struct {
		opened  []string
		columns int
		now     []string
		at      int
		want    bool
	}{
		{[]string{"eins zwei", "drei"}, 10, []string{"eins zwei", "drei"}, 20, true},
		{[]string{"eins zwei", "drei"}, 10, []string{"eins zwei drei"}, 20, true},
		{[]string{"eins zwei", "drei"}, 10, []string{"eins zwei  drei"}, 20, true}, // blanks at the edge are not to be seen
		{[]string{"eins zwei", "drei"}, 10, []string{"eins zweidrei"}, 20, false},
		{[]string{"eins zwei", "drei"}, 10, []string{"eins zwei", "", "drei"}, 20, false},
		{[]string{"eins", "drei"}, 10, []string{"eins drei"}, 20, false},
		{[]string{"aaaaaaaaaa", "bbb"}, 10, []string{"aaaaaaaaaabbb"}, 20, true},
		{[]string{"aaaaaaaaaa", "bbb"}, 10, []string{"aaaaaaaaaa bbb"}, 20, true},
		{[]string{"aaaaaaaaaa", "bbb"}, 10, []string{"aaaaaaaaaa", "bbb"}, 20, true},
		{[]string{"einszwei"}, 10, []string{"eins", "zwei"}, 6, false}, // a word with room is not divided
		{[]string{"eins zwei"}, 10, []string{"eins", "zwei"}, 6, true},
	} {
		if got := matches(rowsOf(t, tc.now...), pattern(rowsOf(t, tc.opened...), tc.columns), tc.at); got != tc.want {
			t.Errorf("%q in %d columns, then %q in %d: %v", tc.opened, tc.columns, tc.now, tc.at, got)
		}
	}
}

func TestClean(t *testing.T) {
	in := "a\x1b[201~b\tc\r\nd\re\x00\u009b201~\x7f\x15\r"
	if got, want := Clean(in), "a[201~b\tc\nd\ne201~\n"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestChunks(t *testing.T) {
	family := "👩\u200d👩\u200d👧" // eight code units
	text := strings.Repeat("x", 599) + family + strings.Repeat(family, 80) + "\n\ny\n"
	var all strings.Builder
	n := 0
	for part := range chunks(text) {
		n++
		all.WriteString(part)
		if units := len([]rune(part)); units > maxChunk || strings.Count(part, "\n") > 1 {
			t.Errorf("a part with %d characters", units)
		}
		if strings.HasPrefix(part, "\u200d") || strings.HasSuffix(part, "\u200d") {
			t.Errorf("an emoji was divided: %q", part)
		}
	}
	if all.String() != text || n != 6 {
		t.Errorf("%d parts, complete: %v", n, all.String() == text)
	}
}
