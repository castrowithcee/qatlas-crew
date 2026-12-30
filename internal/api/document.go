package api

import (
	"bytes"
	"encoding/json"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// SchemaVersion is the version of the published schema. It goes up with every
// change that is not compatible: a method, event, error code, capability,
// field or value that is gone, another type, or a new required argument.
const SchemaVersion = 2

// Document describes the whole interface between a client and a server.
type Document struct {
	Title         string         `json:"title"`
	SchemaVersion int            `json:"schema_version"`
	Protocol      Protocol       `json:"protocol"`
	Messages      map[string]any `json:"messages"`
	Methods       []MethodSchema `json:"methods"`
	Events        []Entry        `json:"events"`
	EventData     map[string]any `json:"event_data"`
	Errors        []Entry        `json:"errors"`
}

// Protocol is the negotiation and framing of the connection.
type Protocol struct {
	Version      int     `json:"version"`
	MinVersion   int     `json:"min_version"`
	Framing      string  `json:"framing"`
	Capabilities []Entry `json:"capabilities"`
}

// MethodSchema describes a method. ProtocolOnly marks one that no command of
// qcrew uses: it is there for the interface alone.
type MethodSchema struct {
	Name         string         `json:"name"`
	Summary      string         `json:"summary"`
	View         ViewNeed       `json:"view,omitempty"`
	Command      string         `json:"command,omitempty"`
	ProtocolOnly bool           `json:"protocol_only,omitempty"`
	Args         map[string]any `json:"args,omitempty"`
	Result       map[string]any `json:"result,omitempty"`
}

const framing = "After the hello and welcome each frame is a four-byte big-endian length, one byte of type " +
	"and the payload. Control frames hold one JSON message of the kinds below. The result of a method " +
	"without one is null. Screens and images travel in binary frames that this document does not describe."

// NewDocument builds the schema of this build.
func NewDocument() Document {
	d := Document{
		Title: "Qatlas Crew API", SchemaVersion: SchemaVersion,
		Protocol: Protocol{Version: proto.Version, MinVersion: proto.MinVersion, Framing: framing,
			Capabilities: Capabilities},
		Messages: messages(), Events: Events, EventData: Schema(Event{}), Errors: Errors,
	}
	for _, m := range Methods {
		s := MethodSchema{Name: m.Name, Summary: m.Summary, View: m.View, Args: Schema(m.Args),
			Result: Schema(m.Result), ProtocolOnly: m.Command == nil && m.UsedBy == ""}
		switch {
		case m.Command != nil:
			s.Command = "qcrew " + m.Command.Path
		case m.UsedBy != "":
			s.Command = "qcrew " + m.UsedBy
		}
		d.Methods = append(d.Methods, s)
	}
	return d
}

// Encode returns the document as the published file holds it.
func (d Document) Encode() ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// messages are the schemas of the control messages and the negotiation.
func messages() map[string]any {
	methods, events := make([]string, len(Methods)), make([]string, len(Events))
	for i, m := range Methods {
		methods[i] = m.Name
	}
	for i, e := range Events {
		events[i] = e.Name
	}
	codes := make([]string, len(Errors))
	for i, e := range Errors {
		codes[i] = e.Name
	}
	failure := Schema(proto.Error{})
	failure["properties"].(map[string]any)["code"].(map[string]any)["enum"] = codes
	failure["properties"].(map[string]any)["data"] = Schema(SudoShared{}) // the only one so far

	id := map[string]any{"type": "integer", "minimum": 1}
	any_ := map[string]any{}
	message := func(kind string, required []string, fields map[string]any) map[string]any {
		fields["kind"] = map[string]any{"type": "string", "enum": []string{kind}}
		return map[string]any{"type": "object", "properties": fields,
			"required": append([]string{"kind"}, required...)}
	}
	hello := func(kind string) map[string]any {
		s := Schema(proto.Hello{})
		s["properties"].(map[string]any)["kind"].(map[string]any)["enum"] = []string{kind}
		return s
	}
	return map[string]any{
		"hello":   hello("hello"),
		"welcome": hello("welcome"),
		string(proto.KindRequest): message("request", []string{"id", "method"}, map[string]any{
			"id": id, "method": map[string]any{"type": "string", "enum": methods}, "params": any_}),
		string(proto.KindResponse): message("response", []string{"id"}, map[string]any{
			"id": id, "result": any_, "error": failure}),
		string(proto.KindEvent): message("event", []string{"seq", "method"}, map[string]any{
			"seq": id, "method": map[string]any{"type": "string", "enum": events}, "params": any_}),
		string(proto.KindError): message("error", []string{"error"}, map[string]any{"id": id, "error": failure}),
	}
}
