package agent

import (
	"regexp"
	"regexp/syntax"
	"unicode/utf8"
)

// matcher answers "does the pattern match anywhere in the text".
//
// Go's \b only knows ASCII words and RE2 has no lookaround, so a pattern with
// \b or \B runs on Go's compiled program in a small backtracker that judges
// the boundary with the Unicode word definition of the Rust regex crate. All
// other patterns use regexp as is.
type matcher struct {
	re   *regexp.Regexp
	prog *syntax.Prog
}

func compilePattern(pattern string) (*matcher, error) {
	goPattern, boundary, err := translatePattern(pattern)
	if err != nil {
		return nil, err
	}
	if !boundary {
		re, err := regexp.Compile(goPattern)
		return &matcher{re: re}, err
	}
	parsed, err := syntax.Parse(goPattern, syntax.Perl)
	if err != nil {
		return nil, err
	}
	prog, err := syntax.Compile(parsed.Simplify())
	if err != nil {
		return nil, err
	}
	return &matcher{prog: prog}, nil
}

func (m *matcher) match(s string) bool {
	if m.re != nil {
		return m.re.MatchString(s)
	}
	return (&walk{prog: m.prog, text: s}).search()
}

// walk is one search. A (instruction, position) pair is explored at most
// once, which keeps the search linear in the product of program and text.
type walk struct {
	prog    *syntax.Prog
	text    string
	visited []uint64
	stack   []state
}

type state struct {
	pc  uint32
	pos int
}

func (w *walk) seen(pc uint32, pos int) bool {
	bit := int(pc)*(len(w.text)+1) + pos
	if w.visited[bit/64]&(1<<(bit%64)) != 0 {
		return true
	}
	w.visited[bit/64] |= 1 << (bit % 64)
	return false
}

func (w *walk) search() bool {
	w.visited = make([]uint64, (len(w.prog.Inst)*(len(w.text)+1)+63)/64)
	for start := 0; start <= len(w.text); start++ {
		w.stack = append(w.stack[:0], state{uint32(w.prog.Start), start})
		if w.run() {
			return true
		}
	}
	return false
}

func (w *walk) run() bool {
	for len(w.stack) > 0 {
		st := w.stack[len(w.stack)-1]
		w.stack = w.stack[:len(w.stack)-1]
		if w.follow(st.pc, st.pos) {
			return true
		}
	}
	return false
}

// follow runs one thread until it dies or matches, pushing the alternatives.
func (w *walk) follow(pc uint32, pos int) bool {
	for !w.seen(pc, pos) {
		inst := &w.prog.Inst[pc]
		switch inst.Op {
		case syntax.InstMatch:
			return true
		case syntax.InstAlt, syntax.InstAltMatch:
			w.stack = append(w.stack, state{inst.Arg, pos})
		case syntax.InstEmptyWidth:
			if !emptyHolds(syntax.EmptyOp(inst.Arg), w.text, pos) {
				return false
			}
		case syntax.InstRune, syntax.InstRune1, syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
			size, ok := consume(inst, w.text[pos:])
			if !ok {
				return false
			}
			pos += size
		case syntax.InstFail:
			return false
		}
		pc = inst.Out
	}
	return false
}

// consume matches one rune instruction against the start of text.
func consume(inst *syntax.Inst, text string) (size int, ok bool) {
	if text == "" {
		return 0, false
	}
	r, size := utf8.DecodeRuneInString(text)
	switch inst.Op {
	case syntax.InstRuneAny:
		return size, true
	case syntax.InstRuneAnyNotNL:
		return size, r != '\n'
	}
	return size, inst.MatchRune(r)
}

// emptyHolds evaluates the zero-width assertions at pos.
func emptyHolds(op syntax.EmptyOp, text string, pos int) bool {
	before, after := rune(-1), rune(-1)
	if pos > 0 {
		before, _ = utf8.DecodeLastRuneInString(text[:pos])
	}
	if pos < len(text) {
		after, _ = utf8.DecodeRuneInString(text[pos:])
	}
	checks := []struct {
		flag syntax.EmptyOp
		ok   bool
	}{
		{syntax.EmptyBeginText, pos == 0},
		{syntax.EmptyEndText, pos == len(text)},
		{syntax.EmptyBeginLine, before == -1 || before == '\n'},
		{syntax.EmptyEndLine, after == -1 || after == '\n'},
		{syntax.EmptyWordBoundary, isWordRune(before) != isWordRune(after)},
		{syntax.EmptyNoWordBoundary, isWordRune(before) == isWordRune(after)},
	}
	for _, c := range checks {
		if op&c.flag != 0 && !c.ok {
			return false
		}
	}
	return true
}
