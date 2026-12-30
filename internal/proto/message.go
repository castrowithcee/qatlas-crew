package proto

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Kind is the kind of a Message.
type Kind string

// Message kinds.
const (
	KindRequest  Kind = "request"
	KindResponse Kind = "response"
	KindEvent    Kind = "event"
	KindError    Kind = "error"
)

// MethodScreenResync asks the server for a full screen of a pane.
const MethodScreenResync = "screen.resync"

const (
	maxMethod  = 128
	maxCode    = 64
	maxMessage = 1024
)

// Error is a failure reported by the peer.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
	// Data is for programs, where the code says what it is.
	Data json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string {
	if e.Message == "" {
		return e.Code
	}
	return e.Code + ": " + e.Message
}

// Message is a control frame: request, response, event or error.
type Message struct {
	Kind   Kind            `json:"kind"`
	ID     uint64          `json:"id,omitempty"`     // request and response, optional on error
	Seq    uint64          `json:"seq,omitempty"`    // events, a running number
	Method string          `json:"method,omitempty"` // request method or event name
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
	// Secret makes Conn.Send overwrite Params, which are JSON already, and every copy it made of them.
	Secret bool `json:"-"`
}

// ErrBadMessage marks a control frame that breaks the format.
var ErrBadMessage = errors.New("proto: invalid message")

func (m *Message) validate() error {
	bad := func(why string) error { return fmt.Errorf("%w: %s %s", ErrBadMessage, m.Kind, why) }
	if len(m.Method) > maxMethod {
		return bad("method too long")
	}
	if e := m.Error; e != nil && (e.Code == "" || len(e.Code) > maxCode || len(e.Message) > maxMessage) {
		return bad("has an invalid error")
	}
	check, ok := map[Kind]func(*Message) bool{
		KindRequest: (*Message).validRequest, KindResponse: (*Message).validResponse,
		KindEvent: (*Message).validEvent, KindError: (*Message).validError,
	}[m.Kind]
	if !ok {
		return fmt.Errorf("%w: unknown kind %q", ErrBadMessage, m.Kind)
	}
	if !check(m) {
		return bad("has the wrong fields")
	}
	return nil
}

func (m *Message) validRequest() bool {
	return m.ID != 0 && m.Method != "" && m.Seq == 0 && m.Result == nil && m.Error == nil
}

func (m *Message) validResponse() bool {
	return m.ID != 0 && m.Seq == 0 && m.Method == "" && m.Params == nil && (m.Result == nil || m.Error == nil)
}

func (m *Message) validEvent() bool {
	return m.Seq != 0 && m.Method != "" && m.ID == 0 && m.Result == nil && m.Error == nil
}

func (m *Message) validError() bool {
	return m.Error != nil && m.Seq == 0 && m.Method == "" && m.Params == nil && m.Result == nil
}

// EncodeMessage validates m and returns its JSON.
func EncodeMessage(m *Message) ([]byte, error) {
	if err := m.validate(); err != nil {
		return nil, err
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	if len(b) > MaxFrame {
		return nil, ErrFrameTooLarge
	}
	return b, nil
}

// DecodeMessage parses and validates a control payload from the peer.
func DecodeMessage(b []byte) (*Message, error) {
	var m Message
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadMessage, err)
	}
	if err := m.validate(); err != nil {
		return nil, err
	}
	return &m, nil
}
