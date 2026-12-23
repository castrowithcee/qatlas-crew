package git

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Report hears what git says while it works. Both functions may be nil, and they may run on several goroutines, one at
// a time.
type Report struct {
	// Progress gets each line of progress with its share in percent, and Say every other line.
	Progress func(line string, percent int)
	Say      func(line string)
}

// talk keeps the last lines git says beside its progress, for an error.
type talk struct {
	Report
	// skip is a text whose lines are left out, where not empty.
	skip string

	mu   sync.Mutex
	said []string
}

// maxSaid is how many lines of git an error repeats, and maxLine how long one may get.
const (
	maxSaid = 100
	maxLine = 4 << 10
)

// progressLine is a line such as "Receiving objects:  45% (450/1000)" in any language.
var progressLine = regexp.MustCompile(`^[^%]+?:\s+(\d{1,3})% \(\d+/\d+\)`)

// credentials and query are the parts of a remote address that may hold a secret.
var (
	credentials = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^/\s'"]*@`)
	query       = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://[^\s'"?]*\?)[^\s'"]+`)
)

// redact takes the secrets out of the addresses in line.
func redact(line string) string {
	return query.ReplaceAllString(credentials.ReplaceAllString(line, "${1}***@"), "${1}***")
}

func (t *talk) take(line string) {
	line = redact(line)
	t.mu.Lock()
	defer t.mu.Unlock()
	if m := progressLine.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
		if percent, err := strconv.Atoi(m[1]); err == nil && t.Progress != nil {
			t.Progress(strings.TrimPrefix(strings.TrimSpace(line), "remote: "), min(percent, 100))
		}
		return
	}
	if strings.TrimSpace(line) == "" || t.skip != "" && strings.Contains(line, t.skip) {
		return
	}
	if t.Say != nil {
		t.Say(line)
	}
	t.said = append(t.said, line)
	if len(t.said) > maxSaid {
		t.said = slices.Delete(t.said, 0, 1)
	}
}

func (t *talk) text() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.Join(t.said, "\n")
}

// lines is a writer that hands on whole lines. A line of progress replaces the one before and ends with "\r".
type lines struct {
	take func(string)
	open []byte
}

func (l *lines) Write(p []byte) (int, error) {
	for _, b := range p {
		if b == '\r' || b == '\n' {
			l.end()
		} else if len(l.open) < maxLine {
			l.open = append(l.open, b)
		}
	}
	return len(p), nil
}

// end hands on the last line, which may lack its break.
func (l *lines) end() {
	if line := strings.TrimRight(string(l.open), " \t"); line != "" {
		l.take(line)
	}
	l.open = l.open[:0]
}
