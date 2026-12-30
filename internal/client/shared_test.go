package client

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// A change that the server refuses for a shared folder goes again after the consent, and only then.
func TestAskingForSharedFolders(t *testing.T) {
	for name, one := range map[string]struct {
		confirm func(api.SudoShared, func(bool))
		want    string // of the error
		sent    []string
	}{
		"nobody sits here": {nil, "sudo_shared: refused", []string{api.MethodFilesCreate}},
		"no": {func(_ api.SudoShared, answer func(bool)) { answer(false) },
			"sudo_shared: others may write in /srv and 1 more", []string{api.MethodFilesCreate}},
		"yes": {func(q api.SudoShared, answer func(bool)) { answer(q.Folders[0].Reason == api.SharedEveryone) },
			"", []string{api.MethodFilesCreate, api.MethodSudoConfirm, api.MethodFilesCreate}},
	} {
		t.Run(name, func(t *testing.T) {
			s, c := attach(t, oneSpace)
			confirmed := false
			s.Answer(api.MethodFilesCreate, func(json.RawMessage) (any, string) {
				if confirmed {
					return api.FileCreated{Root: "/srv"}, ""
				}
				return api.SudoShared{Question: "q", Total: 2, Folders: []api.SharedFolder{
					{Path: "/srv", Reason: api.SharedEveryone}, {Path: "/srv/www", Reason: api.SharedUnknown},
				}}, api.CodeSudoShared
			})
			s.Answer(api.MethodSudoConfirm, func(raw json.RawMessage) (any, string) {
				confirmed = string(raw) == `{"question":"q"}`
				return nil, ""
			})
			c.Sudo.Confirm = one.confirm
			var got []string
			c.Call(api.MethodFilesCreate, api.FilesCreate{Sudo: true}, func(_ json.RawMessage, err error) {
				said := ""
				var e *proto.Error
				if errors.As(err, &e) {
					said = e.Error()
				}
				got = append(got, said)
			})
			testutil.WaitFor(t, deadline, "the answer", func() bool {
				if err := c.Sync(); err != nil {
					t.Fatal(err)
				}
				return len(got) > 0
			})
			if !slices.Equal(got, []string{one.want}) || !slices.Equal(clienttest.Methods(s.Requests()), one.sent) {
				t.Errorf("%q after %q", got, clienttest.Methods(s.Requests()))
			}
		})
	}
}
