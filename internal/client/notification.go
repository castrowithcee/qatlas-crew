package client

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Notifications returns the notifications of programs to show since the last
// call, see api.EventNotification.
func (c *Client) Notifications() []api.Notification {
	out := c.notices
	c.notices = nil
	return out
}

// AnswerNotification says what became of a notification. A refusal is no news:
// whoever asked has stopped waiting.
func (c *Client) AnswerNotification(id uint64, reason string) {
	c.Call(api.MethodNotificationAnswer, api.NotificationAnswer{ID: id, Reason: reason},
		func(json.RawMessage, error) {})
}
