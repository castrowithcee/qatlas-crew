package vt

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	// pathEdge is how many columns a program that breaks its lines itself may
	// leave free at the right of a full row, for a frame or a margin.
	pathEdge = 4
	// maxPathLink bounds the target of a hyperlink.
	maxPathLink = 4096
)

// PathCandidate is text that may name a file or folder.
type PathCandidate struct {
	// Text is the path as written, or a file URL.
	Text string
	URL  bool
	// Line and Column are what follows the path, 0 if nothing does.
	Line, Column int
	Spans        []Span // of the visible screen, in order
}

type pathFinder struct {
	PathText
	windows bool
	limit   int
	out     []PathCandidate
	full    bool
}

// Candidates returns up to limit candidates, and whether these are all. They go
// by the text alone, so most of them do not exist. Of those that share cells the
// earlier one is the better reading. windows says whose paths these are.
func (t PathText) Candidates(windows bool, limit int) ([]PathCandidate, bool) {
	f := &pathFinder{PathText: t, windows: windows, limit: limit}
	for i, line := range t.lines {
		f.links(line)
		f.quoted(line)
		words := pathWords(line)
		for n, word := range words {
			if n == len(words)-1 {
				for _, joined := range f.continued(i, word) {
					f.word(joined)
				}
			}
			f.word(word)
		}
		if f.full {
			break
		}
	}
	return f.out, !f.full
}

func (f *pathFinder) add(cells []pathCell, c PathCandidate) {
	linked := slices.ContainsFunc(cells, func(c pathCell) bool { return c.link != "" })
	if len(cells) > maxPathText || linked && !c.URL {
		return
	}
	for _, cell := range cells {
		if cell.at.Row < 0 || cell.at.Row >= f.rows {
			continue
		}
		end := cell.at.Col + cell.width - 1
		if n := len(c.Spans) - 1; n >= 0 && c.Spans[n].Row == cell.at.Row {
			c.Spans[n].End = end
		} else {
			c.Spans = append(c.Spans, Span{cell.at.Row, cell.at.Col, end})
		}
	}
	switch {
	case c.Spans == nil:
	case len(f.out) == f.limit:
		f.full = true
	default:
		f.out = append(f.out, c)
	}
}

// links adds the hyperlinks to files.
func (f *pathFinder) links(line []pathCell) {
	for from := 0; from < len(line); {
		to, link := from+1, line[from].link
		for to < len(line) && line[to].link == link {
			to++
		}
		if isFileURL(link) && len(link) <= maxPathLink {
			c := PathCandidate{Text: link, URL: true}
			text := pathString(line[from:to])
			if m := pathPlace.FindStringSubmatch(text); m != nil {
				c.Line, c.Column = lineNumber(m[1]), lineNumber(m[2])
			}
			f.add(line[from:to], c)
		}
		from = to
	}
}

func isFileURL(s string) bool { return len(s) >= 7 && strings.EqualFold(s[:7], "file://") }

var closingQuotes = map[rune]string{'"': `"`, '\'': "'", '`': "`", '‘': "’", '“': "”", '„': "“”"}

// quoted adds what stands in quotes, which may hold spaces.
func (f *pathFinder) quoted(line []pathCell) {
	word := func(i int) bool {
		return i >= 0 && i < len(line) && (unicode.IsLetter(line[i].ch) || unicode.IsDigit(line[i].ch))
	}
	escaped := func(i int) bool { return !f.windows && i > 0 && line[i-1].ch == '\\' }
	for i := 0; i < len(line); i++ {
		ends := closingQuotes[line[i].ch]
		if ends == "" || word(i-1) || escaped(i) { // such as an apostrophe
			continue
		}
		for j := i + 1; j < len(line) && j-i <= maxPathText; j++ {
			if strings.ContainsRune(ends, line[j].ch) && !word(j+1) && !escaped(j) {
				f.read(line[i+1:j], pathString(line[j+1:min(j+30, len(line))]))
				i = j
				break
			}
		}
	}
}

// pathWords splits a line at spaces and lines drawn around the text.
func pathWords(line []pathCell) (words [][]pathCell) {
	for from := 0; from < len(line); {
		to := from
		for to < len(line) && !unicode.IsSpace(line[to].ch) && !isDrawing(line[to].ch) {
			to++
		}
		if word := line[from:to]; len(word) > 1 || len(word) == 1 && word[0].ch != '|' {
			words = append(words, word)
		}
		from = to + 1
	}
	return words
}

// isDrawing covers box drawing and block elements.
func isDrawing(r rune) bool { return r >= 0x2500 && r <= 0x259F }

// continued returns the last word of line i joined with the start of the next
// lines, the longest first. A program that breaks its lines itself leaves no
// mark, so this only goes on from a row that is full.
func (f *pathFinder) continued(i int, word []pathCell) (out [][]pathCell) {
	for ; i+1 < len(f.lines) && len(word) < maxPathText; i++ {
		last := word[len(word)-1]
		next := pathWords(f.lines[i+1])
		if f.cols-last.at.Col-last.width > pathEdge || len(next) == 0 {
			break
		}
		word = slices.Concat(word, next[0])
		out = append(out, word)
		if len(next) > 1 {
			break
		}
	}
	slices.Reverse(out)
	return out
}

const (
	leadingQuotes  = "\"'`‘“„«"
	trailingQuotes = "\"'`’”“»"
	punctuation    = ".,;:!?"
)

// word adds the readings of text without spaces: as it is, without the brackets
// around it and in parts.
func (f *pathFinder) word(word []pathCell) {
	whole := trimCells(word, leadingQuotes, trailingQuotes+punctuation)
	f.read(whole, "")
	inner := trimCells(whole, leadingQuotes+"([{<", trailingQuotes+punctuation+")]}>")
	if len(inner) < len(whole) {
		f.read(inner, "")
	}
	if pathScheme.MatchString(pathString(whole)) {
		return
	}
	for from := 0; from < len(inner); {
		to := from
		for to < len(inner) && !isDelimiter(inner[to].ch) && !strings.ContainsRune("<>=", inner[to].ch) {
			to++
		}
		if to-from < len(inner) {
			f.read(trimCells(inner[from:to], leadingQuotes, trailingQuotes+punctuation), "")
		}
		from = to + 1
	}
}

func trimCells(cells []pathCell, leading, trailing string) []pathCell {
	for len(cells) > 0 && strings.ContainsRune(leading, cells[0].ch) {
		cells = cells[1:]
	}
	for len(cells) > 0 && strings.ContainsRune(trailing, cells[len(cells)-1].ch) {
		cells = cells[:len(cells)-1]
	}
	return cells
}

var (
	// pathPlace is a line and maybe a column behind a path.
	pathPlace = regexp.MustCompile(`:([0-9]{1,9})(?::([0-9]{1,9}))?(?:[^0-9A-Za-z]|$)`)
	// pathPlaceAfter is the same behind the quotes around one.
	pathPlaceAfter = regexp.MustCompile(`^(?::|, line )([0-9]{1,9})(?::([0-9]{1,9}))?`)
	pathScheme     = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]+://`)
	pathDrive      = regexp.MustCompile(`^[A-Za-z]:[/\\]`)
)

// read adds the readings of cells as one path, which after follows.
func (f *pathFinder) read(cells []pathCell, after string) {
	text := pathString(cells)
	if !strings.ContainsFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
		return // such as "/" and "..", which always exist
	}
	if pathScheme.MatchString(text) {
		if isFileURL(text) {
			f.add(cells, PathCandidate{Text: text, URL: true})
		}
		return
	}
	drive := 0
	if f.windows && pathDrive.MatchString(text) {
		drive = 2
	}
	colon := strings.IndexByte(text[drive:], ':') + drive
	placed := f.placed(cells, text, drive)
	if colon < drive || !f.windows { // no file on Windows has a colon in its name
		c := PathCandidate{Text: text}
		if m := pathPlaceAfter.FindStringSubmatch(after); m != nil {
			c.Line, c.Column = lineNumber(m[1]), lineNumber(m[2])
		}
		f.add(cells, c)
	}
	if colon > drive && colon != placed { // such as "name:message"
		f.add(cellsOf(cells, colon), PathCandidate{Text: text[:colon]})
	}
}

// placed adds a path with a line behind it, and returns where that path ends.
func (f *pathFinder) placed(cells []pathCell, text string, drive int) int {
	m := pathPlace.FindStringSubmatchIndex(text[drive:])
	if m == nil || drive+m[0] == 0 {
		return -1
	}
	rest, end := text[drive:], m[3]
	c := PathCandidate{Text: text[:drive+m[0]], Line: lineNumber(rest[m[2]:m[3]])}
	if m[4] >= 0 {
		end = m[5]
		c.Column = lineNumber(rest[m[4]:m[5]])
	}
	f.add(cellsOf(cells, drive+end), c)
	return drive + m[0]
}

// cellsOf returns the cells of the first n bytes of the text.
func cellsOf(cells []pathCell, n int) []pathCell {
	i := 0
	for ; i < len(cells) && n > 0; i++ {
		n -= len(cells[i].text)
	}
	return cells[:i]
}

func pathString(cells []pathCell) string {
	var b strings.Builder
	for _, c := range cells {
		b.WriteString(c.text)
	}
	return b.String()
}

func lineNumber(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
