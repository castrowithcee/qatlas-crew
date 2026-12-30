package api

import "maps"

func init() { maps.Copy(fieldDocs, filesSudoDocs) }

const (
	docSudo     = "let the sudo opened on this connection do what the rights of the server are not enough for"
	docNoRights = "only the rights are missing: the same request with sudo for these entries goes on with them"
	docGoesOn   = "undo of an earlier part of the same action, which covers this one too then"
)

var filesSudoDocs = map[string]string{
	"api.FilesList.sudo":         "use the sudo opened on this connection if the rights of the server are not enough",
	"api.FileList.sudo":          "only sudo could list the folder",
	"api.FilesCreate.sudo":       docSudo,
	"api.FilesRename.sudo":       docSudo,
	"api.FilesRenameMany.sudo":   docSudo,
	"api.FilesRenameMany.undo":   docGoesOn,
	"api.EntryRenamed.no_rights": "only the rights are missing: the same request with sudo for these entries, by the path they have now, goes on",
	"api.FilesRemove.sudo":       docSudo,
	"api.FilesRemoveMany.sudo":   docSudo,
	"api.EntryRemoved.no_rights": docNoRights,
	"api.FilesMove.sudo":         docSudo,
	"api.FilesMove.undo":         docGoesOn,
	"api.EntryMoved.no_rights":   docNoRights,
	"api.FilesCopy.sudo":         docSudo,
	"api.FileJobAgain.job":       "job that has ended, from files.copy",
	"api.FileJobAgain.sudo":      docSudo,
	"api.FilesTrash.sudo":        docSudo + "; it goes into the trash of root",
	"api.FilesTrash.undo":        docGoesOn,
	"api.EntryTrashed.no_rights": docNoRights,
	"api.FilesUndo.sudo":         "undo a change that was made with sudo, which has to be open on this connection again",
	"api.EntryUndone.no_rights":  "sudo ended before the entry was reached",
	"api.TrashList.sudo":         "also list the trash of root with the sudo opened on this connection",
	"api.TrashEntryAt.root":      "the entry lies in the trash of root, which only a request with sudo reaches",
	"api.TrashRestore.sudo":      "restore from the trash of root with the sudo opened on this connection",
	"api.TrashErase.sudo":        "delete from the trash of root with the sudo opened on this connection",
	"api.TrashOutcome.no_rights": "the entry lies in the trash of root and no sudo is asked for, or it has ended",
}
