package api

import "maps"

func init() { maps.Copy(fieldDocs, sudoDocs) }

var sudoDocs = map[string]string{
	"api.SudoStart.keep":       "how long sudo stays open: once, 5m, 15m or connection",
	"api.SudoAnswer.password":  "password in base64, none to agree where sudo wants none",
	"api.SudoState.status":     "closed, password, consent or open; password and consent wait for an answer",
	"api.SudoState.again":      "the password before was wrong",
	"api.SudoState.keep":       "how long sudo stays open, as asked",
	"api.SudoState.left_ms":    "milliseconds until sudo ends, none for the end of the connection",
	"api.SudoShared.question":  "name of the question for files.sudo.confirm",
	"api.SudoShared.folders":   "folders on the way where others may write",
	"api.SudoShared.total":     "how many there are, also those that folders leaves out",
	"api.SharedFolder.path":    "the folder",
	"api.SharedFolder.reason":  "owner, everyone, group, entry (which others may replace there) or unknown",
	"api.SharedFolder.name":    "user or group that may write there, or the owner of the entry",
	"api.SudoConfirm.question": "question of the error sudo_shared; the answer holds for its folders until this sudo ends",
}
