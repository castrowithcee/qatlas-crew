package proto

import (
	"encoding/json"
	"reflect"
	"testing"
)

func exampleMessages() map[string]*Message {
	return map[string]*Message{
		"message_request.json":  {Kind: KindRequest, ID: 7, Method: "pane.send_text", Params: json.RawMessage(`{"pane":"p-1","text":"ls\n"}`)},
		"message_response.json": {Kind: KindResponse, ID: 7, Result: json.RawMessage(`{"ok":true}`)},
		"message_failed.json":   {Kind: KindResponse, ID: 8, Error: &Error{Code: "not_found", Message: "no such pane"}},
		"message_event.json":    {Kind: KindEvent, Seq: 42, Method: "pane.exited", Params: json.RawMessage(`{"pane":"p-1","code":0}`)},
		"message_handover.json": {Kind: KindEvent, Seq: 43, Method: CapHandover, Params: json.RawMessage(`{}`)},
		"message_error.json":    {Kind: KindError, Error: &Error{Code: "bad_request", Message: "unknown method"}},
	}
}

func TestMessageExamples(t *testing.T) {
	for name, m := range exampleMessages() {
		b, err := EncodeMessage(m)
		if err != nil {
			t.Fatal(name, err)
		}
		file := example(t, name, string(b)+"\n")
		got, err := DecodeMessage([]byte(file))
		if err != nil || !reflect.DeepEqual(got, m) {
			t.Errorf("%s: decoded %+v, err %v", name, got, err)
		}
	}
}

func TestMessageRefuses(t *testing.T) {
	for name, in := range map[string]string{
		"not json":         `{`,
		"trailing":         `{"kind":"event","seq":1,"method":"x"} {}`,
		"unknown kind":     `{"kind":"hello"}`,
		"request no id":    `{"kind":"request","method":"x"}`,
		"request no meth":  `{"kind":"request","id":1}`,
		"response both":    `{"kind":"response","id":1,"result":1,"error":{"code":"x"}}`,
		"event no seq":     `{"kind":"event","method":"x"}`,
		"error no error":   `{"kind":"error"}`,
		"error empty code": `{"kind":"error","error":{"code":""}}`,
		"long method":      `{"kind":"request","id":1,"method":"` + repeat("a", maxMethod+1) + `"}`,
		"wrong type":       `{"kind":"request","id":"1","method":"x"}`,
	} {
		if _, err := DecodeMessage([]byte(in)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := EncodeMessage(&Message{Kind: KindRequest}); err == nil {
		t.Error("encode accepted an invalid message")
	}
}

func repeat(s string, n int) string {
	b := make([]byte, 0, n*len(s))
	for i := 0; i < n; i++ {
		b = append(b, s...)
	}
	return string(b)
}
