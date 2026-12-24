package api

import "maps"

func init() { maps.Copy(fieldDocs, notifyDocs) }

var notifyDocs = map[string]string{
	"api.NotificationShow.title":    "title, untrusted, cut after 80 characters",
	"api.NotificationShow.body":     "text, untrusted, cut after 240 characters",
	"api.NotificationShow.position": "corner of the display in qcrew: top-left, top-right, bottom-left or bottom-right",
	"api.NotificationShow.sound":    "none, done or request",
	"api.NotificationResult.shown":  "the notification was shown",
	"api.NotificationResult.reason": "shown, disabled, rate_limited, busy or no_foreground_client",
	"api.Notification.id":           "id of the notification",
	"api.NotificationAnswer.id":     "id of the notification",
	"api.NotificationAnswer.reason": "shown, disabled, busy or no_foreground_client",
}
