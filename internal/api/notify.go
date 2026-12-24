package api

const (
	// MethodNotificationShow shows a notification of a program to the person at
	// the client in the foreground, and answers with what became of it.
	MethodNotificationShow = "notification.show" // NotificationShow, NotificationResult
	// MethodNotificationAnswer is what a client says about a notification it was
	// sent. Only the connection it was sent to may answer it.
	MethodNotificationAnswer = "notification.answer" // NotificationAnswer, -
)

// EventNotification hands a client a notification to show, in
// Event.Notification. It is not part of the event log, like EventClipboard, and
// only goes to clients with proto.CapNotify.
const EventNotification = "client.notification"

// What became of a notification.
const (
	NotifyShown       = "shown"
	NotifyDisabled    = "disabled"             // the client has notifications off
	NotifyRateLimited = "rate_limited"         // one was just shown or is still on its way
	NotifyBusy        = "busy"                 // the client shows another one
	NotifyNoClient    = "no_foreground_client" // no client that can show it
)

// The corners of NotificationShow.Position.
const (
	NotifyTopLeft     = "top-left"
	NotifyTopRight    = "top-right"
	NotifyBottomLeft  = "bottom-left"
	NotifyBottomRight = "bottom-right"
)

// The values of NotificationShow.Sound.
const (
	SoundNone    = "none"
	SoundDone    = "done"
	SoundRequest = "request"
)

// The longest title and body of a notification, in characters. Longer ones are
// cut.
const (
	MaxNotifyTitle = 80
	MaxNotifyBody  = 240
)

// NotificationShow is a notification of a program. The texts are untrusted: the
// server removes what is no text and cuts them.
type NotificationShow struct {
	Title    string `json:"title"`
	Body     string `json:"body,omitempty"`
	Position string `json:"position,omitempty"` // of the display in qcrew
	Sound    string `json:"sound,omitempty"`
}

// NotificationResult says whether a notification was shown.
type NotificationResult struct {
	Shown  bool   `json:"shown"`
	Reason string `json:"reason"`
}

// Notification is a notification on its way to a client.
type Notification struct {
	ID uint64 `json:"id"`
	NotificationShow
}

// NotificationAnswer says what a client did with a notification: NotifyShown,
// NotifyDisabled, NotifyBusy or NotifyNoClient if it has no room to show it.
type NotificationAnswer struct {
	ID     uint64 `json:"id"`
	Reason string `json:"reason"`
}
