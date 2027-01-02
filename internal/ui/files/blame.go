package files

import (
	"strings"
	"sync/atomic"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const (
	doBlame     = "blame"
	doHideBlame = "blame.hide"
	doNewer     = "blame.newer"
	doStopBlame = "blame.stop"
)

// blameRefresh is how many refreshes pass before lines that are not committed are asked about again.
const blameRefresh = 5

type blamePhase int

const (
	blameWaits   blamePhase = iota // for the text
	blameLoading                   // the commits
	blameDone
	blameStopped
)

// blameVersion is the file in the working tree, or as it was before a commit.
type blameVersion struct {
	commit, name string    // both empty for the working tree
	after        string    // the commit this version is before
	doc          *document // of an older version, the one of the file otherwise
	of           string    // revision of the text the commits are of
	phase        blamePhase
	asked        int // counts the requests, only the answer to the last one counts
	found        api.GitBlame
	why          string // instead of the commits
}

func (v *blameVersion) uncommitted() bool {
	for _, c := range v.found.Commits {
		if strings.Trim(c.ID, "0") == "" {
			return true
		}
	}
	return false
}

// blaming is a file that shows who changed its lines. The versions go from the working tree back.
type blaming struct {
	versions []*blameVersion
	reader   int
}

// blameReaders counts the views that asked, for GitBlameRead.Reader.
var blameReaders atomic.Int64

// version is the one that shows.
func (f *File) version() *blameVersion {
	if f.blame == nil {
		return nil
	}
	return f.blame.versions[len(f.blame.versions)-1]
}

// shownDoc is the document that shows, which for an older version is not that of the file.
func (f *File) shownDoc() *document {
	if v := f.version(); v != nil && v.doc != nil {
		return v.doc
	}
	return f.doc
}

// older reports that a version before the working tree shows, which cannot be edited.
func (f *File) older() bool { return f.blame != nil && len(f.blame.versions) > 1 }

func (f *File) blameReq(v *blameVersion) api.GitBlameRead {
	return api.GitBlameRead{FilesAt: f.at(), Commit: v.commit, Name: v.name, Reader: f.blame.reader}
}

func (f *File) startBlame() {
	if f.blame == nil {
		if d := f.doc; d.md != nil {
			scrollTo(d.view, f.firstLine(d)-1)
		}
		f.blame = &blaming{versions: []*blameVersion{{}}, reader: int(blameReaders.Add(1))}
		f.askBlame(f.version())
	}
}

func (f *File) endBlame() {
	for f.blame != nil {
		f.stopBlame()
		if f.older() {
			f.version().doc.drop()
			f.blame.versions = f.blame.versions[:len(f.blame.versions)-1]
		} else {
			f.blame = nil
		}
	}
}

// follow asks for the commits again once the text has changed, and now and then while lines are not committed.
func (f *File) follow(again bool) {
	v := f.version()
	if v == nil || v.commit != "" || v.phase == blameStopped {
		return
	}
	if v.of != f.doc.revision || again && v.phase == blameDone && v.uncommitted() {
		f.askBlame(v)
	}
}

// askBlame asks for the commits of the lines that show. Without the text it waits.
func (f *File) askBlame(v *blameVersion) {
	d := f.shownDoc()
	if d.view == nil || !f.shown || v.phase == blameLoading && v.of == d.revision {
		return
	}
	if v.of != d.revision {
		v.found, v.why = api.GitBlame{}, ""
	}
	v.of, v.phase = d.revision, blameLoading
	v.asked++
	asked := v.asked
	direct(f, api.MethodGitBlame, f.blameReq(v), func(res api.GitBlame, err error) {
		if f.blame == nil || asked != v.asked {
			return
		}
		v.phase, v.why = blameDone, ""
		if err != nil && len(v.found.Lines) > 0 {
			return // the commits of the same text stay until the next look
		}
		v.found = res
		switch {
		case err != nil:
			v.why = "Could not read the commits: " + reason(err)
		case res.NotTracked:
			v.why = "Not committed yet: no commit holds this file."
		}
	})
}

// stopBlame ends what loads for the version that shows.
func (f *File) stopBlame() {
	v := f.version()
	if v == nil || v.phase == blameDone || v.phase == blameStopped || len(v.found.Lines) > 0 {
		return
	}
	req := f.blameReq(v)
	req.Stop = true
	direct(f, api.MethodGitBlame, req, func(api.GitBlame, error) {})
	v.phase, v.why = blameStopped, "Stopped loading the commits."
	if d := f.shownDoc(); d.view == nil {
		d.message = "Stopped loading this version."
	}
	v.asked++
}

// loading reports that the version that shows still waits.
func (f *File) loading() bool {
	v := f.version()
	return v != nil && (v.phase == blameLoading && len(v.found.Lines) == 0 || v.phase == blameWaits && v.doc != nil)
}

// commitOfLine is the commit of line, nil without one.
func (f *File) commitOfLine(line int) *api.GitBlameCommit {
	v := f.version()
	if v == nil || line < 0 || line >= len(v.found.Lines) {
		return nil
	}
	if n := v.found.Lines[line]; n >= 0 && n < len(v.found.Commits) {
		return &v.found.Commits[n]
	}
	return nil
}

// before shows the file as it was before the commit of line.
func (f *File) before(line int) {
	c := f.commitOfLine(line)
	switch {
	case c == nil || strings.Trim(c.ID, "0") == "":
		f.say("This line is not committed yet.")
	case c.Previous == "" && c.Boundary && f.version().found.Shallow:
		f.say("The history of this shallow clone ends here.")
	case c.Previous == "":
		f.say("This is the first version of the file.")
	default:
		d := &document{line: f.topLine(f.shownDoc().view) + 1}
		v := &blameVersion{commit: c.Previous, name: c.PreviousName, after: c.ID, doc: d}
		f.blame.versions = append(f.blame.versions, v)
		f.askText(v)
	}
}

// askText reads the text of an older version and then its commits.
func (f *File) askText(v *blameVersion) {
	v.asked++
	asked := v.asked
	direct(f, api.MethodGitBlameText, f.blameReq(v), func(res api.GitBlameText, err error) {
		if f.blame == nil || asked != v.asked {
			return
		}
		content := api.FileContent{Revision: v.commit, Text: res.Text}
		if res.Binary {
			content.Status = api.FileBinary
		}
		if res.Cut {
			v.doc.note = "Only the beginning of this version shows."
		}
		f.took(v.doc, content, err)
		if v.doc.view == nil && v.doc.message != "" {
			v.phase = blameStopped
			return
		}
		f.askBlame(v)
	})
}

// newer returns to the version the person came from.
func (f *File) newer() {
	if !f.older() {
		return
	}
	f.stopBlame()
	f.version().doc.drop()
	f.blame.versions = f.blame.versions[:len(f.blame.versions)-1]
	f.ClearSelection()
	f.follow(false)
}
