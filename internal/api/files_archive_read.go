package api

import "maps"

// A server with proto.CapFilesArchive lists and reads what a .zip, .tar, .tar.gz or .tgz file holds, on its own
// machine and for reading only. The path of the archive, as a folder, lists its top, and a path below it names an
// entry: "backup.tar.gz/docs/a.txt". files.list, files.read, files.copy and files.transfer.* take such paths.
// Nothing moves out of an archive, and every change in one is refused with CodeArchiveReadOnly. A folder with the
// name of an archive stays a folder, and an archive inside an archive stays a file.

// The error codes of requests about archives.
const (
	CodeArchiveReadOnly  = "archive_read_only"
	CodeArchiveDamaged   = "archive_damaged"
	CodeArchiveEncrypted = "archive_password"
	CodeArchiveTooLarge  = "archive_too_large"
)

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.FileEntry.archive":     "a file, or a link to one, that files.list opens like a folder, only with the capability files.archive",
		"api.FileList.read_only":    "the folder is an archive or lies in one, nothing in it can be changed",
		"api.FileContent.read_only": "the file lies in an archive and cannot be changed",
	})
}
