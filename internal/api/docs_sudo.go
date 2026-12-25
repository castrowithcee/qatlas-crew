package api

import "maps"

func init() { maps.Copy(fieldDocs, sudoDocs) }

var sudoDocs = map[string]string{
	"api.SudoStart.keep":      "how long sudo stays open: once, 5m, 15m or connection",
	"api.SudoAnswer.password": "password in base64, none to agree where sudo wants none",
	"api.SudoState.status":    "closed, password, consent or open; password and consent wait for an answer",
	"api.SudoState.again":     "the password before was wrong",
	"api.SudoState.keep":      "how long sudo stays open, as asked",
	"api.SudoState.left_ms":   "milliseconds until sudo ends, none for the end of the connection",
}
