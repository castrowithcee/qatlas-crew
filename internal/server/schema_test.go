package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/jsonschema"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// publishedSchema is the published file, closed against fields it does not list, so that
// every message the test client reads is held to it.
type publishedSchema struct {
	Messages  map[string]map[string]any `json:"messages"`
	Methods   []api.MethodSchema        `json:"methods"`
	EventData map[string]any            `json:"event_data"`

	args, results map[string]json.RawMessage
	kinds         map[string]json.RawMessage
	events        json.RawMessage
}

var published = sync.OnceValues(func() (*publishedSchema, error) {
	b, err := os.ReadFile("../../api/qcrew-api.schema.json")
	if err != nil {
		return nil, err
	}
	s := &publishedSchema{args: map[string]json.RawMessage{}, results: map[string]json.RawMessage{},
		kinds: map[string]json.RawMessage{}}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	raw := func(v map[string]any) json.RawMessage {
		if v == nil {
			return nil
		}
		closeObjects(v)
		out, _ := json.Marshal(v) // it was just read
		return out
	}
	for kind, v := range s.Messages {
		s.kinds[kind] = raw(v)
	}
	for _, m := range s.Methods {
		s.args[m.Name], s.results[m.Name] = raw(m.Args), raw(m.Result)
	}
	s.events = raw(s.EventData)
	return s, nil
})

func closeObjects(v any) {
	switch x := v.(type) {
	case map[string]any:
		if x["properties"] != nil {
			x["additionalProperties"] = false
		}
		for _, e := range x {
			closeObjects(e)
		}
	case []any:
		for _, e := range x {
			closeObjects(e)
		}
	}
}

func validate(schema, value json.RawMessage) error {
	d := json.NewDecoder(bytes.NewReader(value))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return err
	}
	return jsonschema.Validate(schema, v, jsonschema.Strict)
}

// check holds a message of the server to the schema. request is what it
// answers, nil for an event or an answer nobody waits for.
func (s *publishedSchema) check(m, request *proto.Message) error {
	whole, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := validate(s.kinds[string(m.Kind)], whole); err != nil {
		return fmt.Errorf("%s message: %w", m.Kind, err)
	}
	switch {
	case m.Kind == proto.KindEvent:
		return s.part(m.Method+" event", s.events, m.Params, m.Method != api.EventReset)
	case request == nil || m.Error != nil:
		return nil
	}
	// Only a request the server accepted has to fit, and not one that a test sends without any arguments.
	given := !slices.Contains([]string{"", "null", "{}"}, string(request.Params))
	if args := s.args[request.Method]; args != nil && given {
		if err := s.part(request.Method+" arguments", args, request.Params, true); err != nil {
			return err
		}
	}
	result := m.Result
	if s.results[request.Method] == nil && string(result) == "null" { // the same as no result
		result = nil
	}
	return s.part(request.Method+" result", s.results[request.Method], result, s.results[request.Method] != nil)
}

func (s *publishedSchema) part(what string, schema, value json.RawMessage, wanted bool) error {
	switch {
	case !wanted && len(value) == 0:
		return nil
	case !wanted || len(value) == 0 || schema == nil:
		return fmt.Errorf("%s: %q does not match what the schema announces", what, value)
	}
	if err := validate(schema, value); err != nil {
		return fmt.Errorf("%s: %w in %s", what, err, value)
	}
	return nil
}

// checkSchema is called for every message a test client reads.
func checkSchema(t *testing.T, m, request *proto.Message) {
	s, err := published()
	if err == nil {
		err = s.check(m, request)
	}
	if err != nil {
		t.Errorf("schema: %v", err)
	}
}

// TestSchemaRejects shows that the check of the test client is not empty.
func TestSchemaRejects(t *testing.T) {
	s, err := published()
	if err != nil {
		t.Fatal(err)
	}
	request := &proto.Message{Kind: proto.KindRequest, ID: 1, Method: api.MethodSpaceCreate}
	response := func(result string) *proto.Message {
		return &proto.Message{Kind: proto.KindResponse, ID: 1, Result: json.RawMessage(result)}
	}
	if err := s.check(response(`{"space":"sp_1","tab":"tb_2","pane":"pn_3"}`), request); err != nil {
		t.Errorf("a good answer: %v", err)
	}
	for name, m := range map[string]*proto.Message{
		"missing field": response(`{"space":"sp_1","tab":"tb_2"}`),
		"unknown field": response(`{"space":"sp_1","tab":"tb_2","pane":"pn_3","more":1}`),
		"wrong type":    response(`{"space":1,"tab":"tb_2","pane":"pn_3"}`),
		"unknown code":  {Kind: proto.KindResponse, ID: 1, Error: &proto.Error{Code: "nope"}},
		"unknown event": {Kind: proto.KindEvent, Seq: 1, Method: "nope", Params: json.RawMessage(`{}`)},
		"event data": {Kind: proto.KindEvent, Seq: 1, Method: api.EventBell,
			Params: json.RawMessage(`{"pane":2}`)},
	} {
		if s.check(m, request) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
