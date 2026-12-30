package api

import "maps"

func init() { maps.Copy(fieldDocs, fileDocs) }

var fileDocs = map[string]string{
	"api.FilesAt.space": "space whose folder is the root, or a worktree group or a tab without a terminal, not needed with root",
	"api.FilesAt.root":  "another absolute folder as the root, to leave that of the space on purpose",
	"api.FilesAt.path":  "path below the root with / between names, empty for the root",

	"api.FilesList.offset":   "number of entries to leave out, the next of the part before",
	"api.FilesList.revision": "revision last seen, to learn only that nothing changed",
	"api.FileList.root":      "the root that was used",
	"api.FileList.revision":  "changes with the entries of the folder",
	"api.FileList.unchanged": "the folder is as at the revision given, no entries follow",
	"api.FileList.entries":   "folders first, then by name",
	"api.FileList.total":     "number of entries in all parts",
	"api.FileList.next":      "offset of the next part, 0 after the last",
	"api.FileList.truncated": "the folder holds more than is listed",
	"api.FileEntry.name":     "name of the entry, untrusted",
	"api.FileEntry.kind":     "file, dir, link or other",
	"api.FileEntry.size":     "bytes of a file",
	"api.FileEntry.modified": "last change, Unix time in milliseconds",
	"api.FileEntry.hidden":   "starts with a dot or is hidden by the system",
	"api.FileEntry.target":   "where a link points, untrusted",
	"api.FileEntry.open_dir": "a link to a folder below the root, which can be listed",
	"api.FileEntry.broken":   "the name is not valid UTF-8 and cannot be used in a path",
	"api.FileEntry.owner":    "user the entry belongs to, none for the one of the server, untrusted",

	"api.FilesRead.sudo":        "use the sudo opened on this connection if the rights of the server are not enough",
	"api.FilesRead.revision":    "revision last seen, to learn only that nothing changed",
	"api.FileContent.root":      "the root that was used",
	"api.FileContent.revision":  "changes with the content",
	"api.FileContent.unchanged": "the file is as at the revision given",
	"api.FileContent.status":    "text, binary or too_large",
	"api.FileContent.text":      "content as UTF-8, untrusted",
	"api.FileContent.encoding":  "utf-8, utf-8-bom, utf-16le or utf-16be",
	"api.FileContent.size":      "bytes of the file",
	"api.FileContent.modified":  "last change, Unix time in milliseconds",
	"api.FileContent.sudo":      "only sudo could read the file, no draft of it is kept",
	"api.FileContent.owner":     "user the file belongs to, none for the one of the server, untrusted",

	"api.FilesSearch.query":   "text to find, without case unless it has a capital letter",
	"api.FilesSearch.ignored": "also search what git ignores",
	"api.FileMatches.root":    "the root that was used",
	"api.FileMatches.matches": "findings, near folders first",
	"api.FileMatches.end":     "why the search stopped early: entries, time, matches or canceled",
	"api.FileMatches.limit":   "the limit that was reached, in entries, seconds or matches",
	"api.FileMatch.path":      "path below the root, untrusted",
	"api.FileMatch.kind":      "file, dir, link or other",
	"api.FileMatch.hidden":    "the entry or a folder above it is hidden",
	"api.FileMatch.mark":      "mark of git, for a finding of a name, as in files.marks",
	"api.FileMatch.line":      "line from 1, for a finding in a content",
	"api.FileMatch.text":      "the line, shortened, untrusted",

	"api.FilesMarks.revision": "revision last seen, to learn only that nothing changed",
	"api.FileMarks.root":      "the root that was used",
	"api.FileMarks.revision":  "changes with the marks",
	"api.FileMarks.unchanged": "the marks are as at the revision given",
	"api.FileMarks.marks":     "ignored, staged, new, modified or conflict by entry name",
	"api.FileMarks.ignored":   "git ignores the folder itself",
	"api.FileMarks.truncated": "there are more marks than listed",
}
