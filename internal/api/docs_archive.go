package api

import "maps"

func init() { maps.Copy(fieldDocs, archiveDocs) }

var archiveDocs = map[string]string{
	"api.FilesPack.names":      "names of the entries in the folder, without a path",
	"api.FilesPack.name":       "name of the archive; a taken one gets a number",
	"api.FilesPack.format":     "zip or tar.gz; a download is a zip file",
	"api.FileJobStarted.job":   "job to read with files.job.read",
	"api.FileJobRef.job":       "job of files.pack, files.unpack, files.pack.download or files.copy",
	"api.FileJob.done":         "the job has ended",
	"api.FileJob.failed":       "it failed or was stopped, and nothing was made; what files.copy has done by then stays",
	"api.FileJob.reason":       "why it failed",
	"api.FileJob.entry":        "entry in work, untrusted",
	"api.FileJob.files":        "files and links done, for files.copy also folders",
	"api.FileJob.total_files":  "files and links in all, 0 while unknown, for files.copy also folders",
	"api.FileJob.bytes":        "bytes done",
	"api.FileJob.total_bytes":  "bytes in all, 0 while unknown",
	"api.FileJob.root":         "folder the path is relative to, for a download the private folder of the archive",
	"api.FileJob.path":         "path of the new archive or folder",
	"api.FileJob.left":         "the first entries that stayed out",
	"api.FileJob.left_count":   "number of entries that stayed out",
	"api.FileJob.unread":       "the first entries that could not be read, so no archive was made",
	"api.FileJob.unread_count": "number of entries that could not be read",
	"api.FileJob.leftover":     "a temporary folder could not be removed",
	"api.FileLeft.name":        "name in the archive or below the folder, untrusted",
	"api.FileLeft.reason":      "why it stayed out",
}
