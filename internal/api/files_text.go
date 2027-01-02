package api

import "maps"

// The methods for text files of up to 20 MiB, which travel in parts as bytes of UTF-8. A server without
// proto.CapFilesText lacks them and has only files.read, files.write and the methods for whole drafts.
//
// A text on its way belongs to the connection that opened it, which has a few at a time. It ends with its last part,
// with files.text.close, with the connection, or after minutes without a request for it.
const (
	MethodTextOpen   = "files.text.open"   // FilesTextOpen, FileTextOpened
	MethodTextRead   = "files.text.read"   // FilesTextRead, FileTextPart
	MethodTextSave   = "files.text.save"   // FilesTextSave, FileTextSaved
	MethodTextWrite  = "files.text.write"  // FilesTextWrite
	MethodTextCommit = "files.text.commit" // FilesText, FileTextSaved
	MethodTextClose  = "files.text.close"  // FilesText
	MethodDraftOpen  = "files.draft.open"  // DraftOpen, DraftOpened
	MethodDraftPatch = "files.draft.patch" // DraftPatch, DraftPatched
)

const (
	// MaxTextPart is the largest part of a text.
	MaxTextPart = 512 << 10
	// MaxTextEdits is how many edits one DraftPatch has.
	MaxTextEdits = 1000
)

// FileOpen is what FileTextSaved.Status says, besides what FileWritten.Status says, if the text has to follow.
const FileOpen = "open"

// FilesText names a text on its way on this connection.
type FilesText struct {
	Transfer uint64 `json:"transfer"`
}

// FilesTextOpen reads a text file. What follows the first part is read with files.text.read.
type FilesTextOpen struct {
	FilesAt
	// Revision and Stamp are those last seen. Without Stamp a large file is read to find out that it is the same.
	Revision string `json:"revision,omitempty"`
	Stamp    string `json:"stamp,omitempty"`
	// First is how many bytes the answer may hold, MaxTextPart at most.
	First int `json:"first,omitempty"`
	// Sudo is as in FilesRead.
	Sudo bool `json:"sudo,omitempty"`
}

// FileTextOpened is a file as one single state of it. Text stays empty.
type FileTextOpened struct {
	FileContent
	// Changed says that the file was written to while it was read. Nothing else is set.
	Changed bool   `json:"changed,omitempty"`
	Stamp   string `json:"stamp,omitempty"` // for FilesTextOpen, only of a large file
	TextParts
}

// TextParts is the first part of a text.
type TextParts struct {
	Bytes    int    `json:"bytes,omitempty"` // of the whole text
	Data     []byte `json:"data,omitempty"`
	Transfer uint64 `json:"transfer,omitempty"` // names the rest, 0 if there is none
}

// FilesTextRead reads a part of a text. The last byte ends it.
type FilesTextRead struct {
	FilesText
	Offset int `json:"offset"`
	Size   int `json:"size"`
}

// FileTextPart is a part of a text. It is of the state that was opened, also with Changed.
type FileTextPart struct {
	Data []byte `json:"data"`
	// Changed says that the file is another one by now. That is not known of one that only sudo could read.
	Changed bool `json:"changed,omitempty"`
}

// FilesTextSave saves the text of a file, if the file still has Revision. With less than Size bytes of Data the rest
// follows with files.text.write and files.text.commit, and the file stays as it is until then.
type FilesTextSave struct {
	FilesAt
	Revision string `json:"revision,omitempty"`
	Encoding string `json:"encoding,omitempty"`
	EOL      string `json:"eol,omitempty"`
	Size     int    `json:"size"` // bytes of the whole text
	Data     []byte `json:"data,omitempty"`
	// Sudo is as in FilesWrite.
	Sudo bool `json:"sudo,omitempty"`
	// Draft collects bytes for DraftPatch.Transfer instead. Only FilesAt and Size count then.
	Draft bool `json:"draft,omitempty"`
}

// FileTextSaved says whether the text was saved.
type FileTextSaved struct {
	Root     string `json:"root"`
	Status   string `json:"status"`
	Revision string `json:"revision,omitempty"` // of the file now, empty if it is gone
	Transfer uint64 `json:"transfer,omitempty"` // with FileOpen
}

// FilesTextWrite is the next part of a text that is saved. One that does not fit ends it.
type FilesTextWrite struct {
	FilesText
	Offset int    `json:"offset"`
	Data   []byte `json:"data"`
}

// TextEdit replaces Drop bytes of a text from At on by the next Add bytes of those that come along.
type TextEdit struct {
	At   int `json:"at"`
	Drop int `json:"drop,omitempty"`
	Add  int `json:"add,omitempty"`
}

// DraftPatch keeps the unsaved text of a file by what has changed since the draft kept last, or since the file.
type DraftPatch struct {
	FilesAt
	// Base is the checksum of the text that Edits are for, and Sum that of the result: the first 16 bytes of its
	// SHA-256 in hexadecimal digits. An empty Base is the empty text.
	Base  string     `json:"base,omitempty"`
	Sum   string     `json:"sum"`
	Edits []TextEdit `json:"edits"` // in their order, MaxTextEdits at most
	// Data is all that Edits add, one after the other. Transfer names it instead if it does not fit a part.
	Data     []byte `json:"data,omitempty"`
	Transfer uint64 `json:"transfer,omitempty"`
	Revision string `json:"revision"`
	Encoding string `json:"encoding"`
	EOL      string `json:"eol,omitempty"`
}

// DraftPatched says whether the draft is kept.
type DraftPatched struct {
	DraftStored
	// Unknown says that neither the draft nor the file has the text of Base. Nothing was kept.
	Unknown bool `json:"unknown,omitempty"`
}

// DraftOpen reads the unsaved text of a file as FilesTextOpen reads the file.
type DraftOpen struct {
	FilesAt
	First int `json:"first,omitempty"`
	// Look only asks whether there is one.
	Look bool `json:"look,omitempty"`
}

// DraftOpened is the unsaved text of a file, if the server has one. Text stays empty.
type DraftOpened struct {
	Draft
	TextParts
}

func init() {
	maps.Copy(values, map[string][]string{
		"api.FilesTextSave.eol":    eols,
		"api.FileTextSaved.status": {FileSaved, FileChanged, FileOpen},
		"api.DraftPatch.eol":       eols,
	})
	maps.Copy(fieldDocs, textDocs)
}

var textDocs = map[string]string{
	"api.FilesText.transfer":     "text as opened on this connection",
	"api.FilesTextOpen.revision": "revision last seen, to learn only that nothing changed",
	"api.FilesTextOpen.stamp":    "stamp last seen with that revision, so that a large file need not be read for that",
	"api.FilesTextOpen.first":    "how many bytes of the text the answer may hold, 512 KiB at most",
	"api.FilesTextOpen.sudo":     "use the sudo opened on this connection if the rights of the server are not enough",
	"api.FileTextOpened.changed": "the file was written to while it was read, ask again; nothing else is set",
	"api.FileTextOpened.stamp":   "changes whenever the file is written, only of a large file",
	"api.TextParts.bytes":        "bytes of the whole text as UTF-8",
	"api.TextParts.data":         "first part of the text as UTF-8, base64, untrusted; it may end within a character",
	"api.TextParts.transfer":     "text to read the rest of, none if this was all",
	"api.FilesTextRead.offset":   "where the part starts",
	"api.FilesTextRead.size":     "bytes to read, 512 KiB at most",
	"api.FileTextPart.data":      "bytes of the text as UTF-8, base64, untrusted",
	"api.FileTextPart.changed":   "the file is another one by now, the part is still of the one that was opened",
	"api.FilesTextSave.revision": "revision the text replaces",
	"api.FilesTextSave.encoding": "encoding of the file, as read",
	"api.FilesTextSave.eol":      "line endings as read: lf, crlf, mixed or none; mixed writes the text as it is",
	"api.FilesTextSave.size":     "bytes of the whole text as UTF-8",
	"api.FilesTextSave.data":     "the whole text as UTF-8, base64, if it fits a part, or none",
	"api.FilesTextSave.sudo":     "use the sudo opened on this connection if the rights of the server are not enough",
	"api.FilesTextSave.draft":    "collect the bytes for files.draft.patch instead",
	"api.FileTextSaved.root":     "folder the path is relative to",
	"api.FileTextSaved.status":   "saved, changed, which wrote nothing, or open if the text has to follow",
	"api.FileTextSaved.revision": "revision of the file now, none if it is gone",
	"api.FileTextSaved.transfer": "text to send the parts of, with the status open",
	"api.FilesTextWrite.offset":  "where the part starts, which is where the one before ended",
	"api.FilesTextWrite.data":    "bytes of the text as UTF-8, base64, 512 KiB at most",
	"api.TextEdit.at":            "where the edit starts, in bytes of the text before all edits",
	"api.TextEdit.drop":          "how many bytes to leave out there",
	"api.TextEdit.add":           "how many of the bytes that come along to put there",
	"api.DraftPatch.base":        "checksum of the text before the edits, which is the last draft or the file, none for the empty text",
	"api.DraftPatch.sum":         "checksum of the text after the edits: half of its SHA-256 in hexadecimal digits",
	"api.DraftPatch.edits":       "changes in their order, none in the way of another, 1000 at most",
	"api.DraftPatch.data":        "all bytes that the edits add, one after the other, base64, 512 KiB at most",
	"api.DraftPatch.transfer":    "text with these bytes instead, opened with draft",
	"api.DraftPatch.revision":    "revision the editing started from",
	"api.DraftPatch.encoding":    "encoding of the file, as read",
	"api.DraftPatch.eol":         "line endings, as read",
	"api.DraftPatched.unknown":   "neither the draft nor the file has the base, nothing was kept",
	"api.DraftOpen.first":        "how many bytes of the text the answer may hold, 512 KiB at most",
	"api.DraftOpen.look":         "only say whether there is a draft",
}
