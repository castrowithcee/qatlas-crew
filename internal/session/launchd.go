package session

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The description and the names of the launchd jobs of launch_darwin.go,
// without build tags so that every platform tests them. Both follow herdr
// (Apache-2.0, see THIRD_PARTY_NOTICES.md).

// jobPrefix is followed by the process id of the client and the time in
// nanoseconds.
const jobPrefix = "io.github.castrowithcee.qcrew.launcher."

// oldJobAge is far longer than a launcher may take to come up.
const oldJobAge = time.Minute

func jobLabel(pid int, now time.Time) string {
	return fmt.Sprintf("%s%d.%d", jobPrefix, pid, now.UnixNano())
}

// oldJobs returns the labels in a listing of launchd that are ours and old
// enough. They may still run.
func oldJobs(listing string, now time.Time) []string {
	var out []string
	for _, word := range strings.Fields(listing) {
		rest, ours := strings.CutPrefix(word, jobPrefix)
		pid, nanos, _ := strings.Cut(rest, ".")
		_, perr := strconv.ParseUint(pid, 10, 32)
		started, terr := strconv.ParseInt(nanos, 10, 64)
		if ours && perr == nil && terr == nil && now.Sub(time.Unix(0, started)) >= oldJobAge && !slices.Contains(out, word) {
			out = append(out, word)
		}
	}
	return out
}

// jobFormat runs once and never again. The server must survive the end of the
// job, and keeps the normal scheduling priority.
const jobFormat = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
<key>Label</key>
<string>%s</string>
<key>ProgramArguments</key>
<array>
%s</array>
<key>StandardInPath</key>
<string>/dev/null</string>
<key>StandardOutPath</key>
<string>/dev/null</string>
<key>StandardErrorPath</key>
<string>/dev/null</string>
<key>RunAtLoad</key>
<true/>
<key>KeepAlive</key>
<false/>
<key>AbandonProcessGroup</key>
<true/>
<key>ProcessType</key>
<string>Interactive</string>
<key>Umask</key>
<integer>%d</integer>
</dict>
</plist>
`

var xmlText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

// jobFile describes the job that runs args once. It fails if the file cannot
// hold a value unchanged.
func jobFile(label string, args []string, umask int) (string, error) {
	var list strings.Builder
	for _, a := range args {
		if !utf8.ValidString(a) || strings.ContainsFunc(a, func(r rune) bool {
			return unicode.IsControl(r) || r == '\ufffe' || r == '\uffff'
		}) {
			return "", errors.New("launchd cannot take the path or an argument of the program")
		}
		fmt.Fprintf(&list, "<string>%s</string>\n", xmlText.Replace(a))
	}
	return fmt.Sprintf(jobFormat, xmlText.Replace(label), list.String(), umask), nil
}
