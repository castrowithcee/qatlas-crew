package api

import "maps"

func init() { maps.Copy(fieldDocs, backgroundDocs) }

var backgroundDocs = map[string]string{
	"api.ClientBackground.background": "true for the background, false for the foreground",
	"api.ClientAttach.background":     "start in the background, without screens and without a say in sizes",
}
