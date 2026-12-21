package agent

import "testing"

// The expectations follow the Rust regex crate: \s, \w, \d, \b and
// \p{Alphabetic} know Unicode, so a no-break space is white space and an
// accented letter is part of a word.

func matchOne(t *testing.T, pattern, text string) bool {
	t.Helper()
	m, err := compilePattern(pattern)
	if err != nil {
		t.Fatalf("compile %q: %v", pattern, err)
	}
	return m.match(text)
}

func TestUnicodeWhitespace(t *testing.T) {
	spaces := []string{"\u00a0", "\u2003", "\u202f", "\u3000", "\u0085", "\u000b", "\u1680", "\u2028"}
	for _, sp := range spaces {
		if !matchOne(t, `^a\sb$`, "a"+sp+"b") {
			t.Errorf(`\s does not match %U`, []rune(sp)[0])
		}
		if matchOne(t, `^a\Sb$`, "a"+sp+"b") {
			t.Errorf(`\S matches %U`, []rune(sp)[0])
		}
		if !matchOne(t, `^a[\s,]b$`, "a"+sp+"b") || matchOne(t, `^a[^\s]b$`, "a"+sp+"b") {
			t.Errorf(`\s in a class wrong for %U`, []rune(sp)[0])
		}
		if !matchOne(t, `^a[\S]b$`, "axb") || matchOne(t, `^a[\S]b$`, "a"+sp+"b") {
			t.Errorf(`\S in a class wrong for %U`, []rune(sp)[0])
		}
	}
	// Zero width space and the soft hyphen are not White_Space.
	for _, no := range []string{"\u200b", "\u00ad", "x"} {
		if matchOne(t, `^a\sb$`, "a"+no+"b") {
			t.Errorf(`\s matches %U`, []rune(no)[0])
		}
	}
	if matchOne(t, `^a\sb$`, "a\u00a0\u00a0b") || !matchOne(t, `^a\s+b$`, "a\u00a0\u00a0b") {
		t.Error(`repetition of \s wrong`)
	}
}

func TestUnicodeWordAndDigit(t *testing.T) {
	for _, tc := range []struct {
		pattern, text string
		want          bool
	}{
		{`^\w+$`, "caf\u00e9", true},
		{`^\w+$`, "\u0434\u0430", true},
		{`^\w+$`, "a_b\u0301", true}, // underscore and combining mark
		{`^\w+$`, "a\u00a0b", false},
		{`^\W$`, "\u00a0", true},
		{`^\W$`, "\u00e9", false},
		{`^\d+$`, "\u0663\u0664", true}, // Arabic-Indic digits
		{`^\D$`, "\u0663", false},
		{`^[\w.-]+$`, "kimi-\u00e9.x", true},
		{`^\p{Alphabetic}+$`, "\u00e9\u24b6", true}, // Other_Alphabetic circled A
		{`^\p{Alphabetic}$`, "1", false},
		{`^\P{Alphabetic}$`, "1", true},
		{`^[\p{Alphabetic}]$`, "\u00e9", true},
	} {
		if got := matchOne(t, tc.pattern, tc.text); got != tc.want {
			t.Errorf("%q on %q = %v, want %v", tc.pattern, tc.text, got, tc.want)
		}
	}
}

func TestUnicodeWordBoundary(t *testing.T) {
	for _, tc := range []struct {
		pattern, text string
		want          bool
	}{
		{`Accept\b`, "Accept", true},
		{`Accept\b`, "Accept now", true},
		{`Accept\b`, "Accept\u00a0now", true}, // no-break space ends the word
		{`Accept\b`, "Accept\u00a0", true},
		{`Accept\b`, "Accept\u00e9", false}, // an accented letter continues it
		{`Accept\b`, "Accept\u0663", false},
		{`Accept\b`, "Accept_", false},
		{`\bto\b`, "go to it", true},
		{`\bto\b`, "\u00e9to", false},
		{`\bto\b`, "\u00a0to\u00a0", true},
		{`\bto\b`, "toast", false},
		{`\Bto`, "\u00e9to", true},
		{`\Bto`, " to", false},
		{`^\s*\x{276F}?\s*Accept\b`, "\u00a0\u276f\u00a0Accept\u00a0", true},
		{`(?i)\bkimi[-\w.]*\s+thinking\b.*\[1\s+agents?`, "Kimi-\u00e9\u00a0thinking [1\u00a0agent", true},
		{`(?m)^x\b`, "a\nx\u00e9\n", false},
		{`(?m)^x\b`, "a\nx\u00a0\n", true},
		{`x\b\z`, "x", true},
		{`x\b\n`, "x\n", true},
		{`ing\b`, "running\u00e9", false},
	} {
		if got := matchOne(t, tc.pattern, tc.text); got != tc.want {
			t.Errorf("%q on %q = %v, want %v", tc.pattern, tc.text, got, tc.want)
		}
	}
}

func TestEscapesAndFlags(t *testing.T) {
	for _, tc := range []struct {
		pattern, text string
		want          bool
	}{
		{`\u2800`, "\u2800", true},
		{`^[\u2800-\u28FF]+$`, "\u2801\u28ff", true},
		{`^\u{fe0f}$`, "\ufe0f", true},
		{`^[\u{fe0e}\u{fe0f}]$`, "\ufe0e", true},
		{`^\x{276F}$`, "\u276f", true},
		{`^\x20$`, " ", true},
		{`(?x) a  b # comment` + "\n" + ` c`, "abc", true},
		{`(?x) a  b`, "a b", false},
		{`(?x)a\ b`, "a b", true},
		{`(?imx)^ [a-z] +$`, "AbC", true},
		{`(?x: a b ) c`, "ab c", true},
		{`(?x)(?-x: a) b`, " ab", true},
		{`(?s)a.b`, "a\nb", true},
		{`a.b`, "a\nb", false},
		{`(?m)^b$`, "a\nb\nc", true},
		{`a\z`, "a\n", false},
		{`\Aa`, "a", true},
		{`[[:alpha:]]+`, "x", true},
		{`^[]a]+$`, "]a", true},
	} {
		if got := matchOne(t, tc.pattern, tc.text); got != tc.want {
			t.Errorf("%q on %q = %v, want %v", tc.pattern, tc.text, got, tc.want)
		}
	}
}

func TestPatternErrors(t *testing.T) {
	for _, p := range []string{"[", `(?=a)`, `a\`, `[a[b]]`, `[a&&b]`, `\u12`, `\u{12`, `\p{Nope}`, `(a`, `(?x`, `a)`} {
		if _, err := compilePattern(p); err == nil {
			t.Errorf("%q compiled", p)
		}
	}
}

// A search must stay linear: a pattern that backtracks exponentially in a
// naive engine finishes at once, with and without the boundary matcher.
func TestNoBlowUp(t *testing.T) {
	text := string(make([]byte, 0)) + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa!"
	if matchOne(t, `^(a+)+$`, text) || matchOne(t, `\b(a+)+$`, text) {
		t.Error("unexpected match")
	}
}
