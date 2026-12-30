package files

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
)

// inShared has the server ask before the first save with sudo.
func inShared(t *testing.T) *sudoFixture {
	t.Helper()
	f := sudoOpened(t, api.SudoFiveMinutes, false)
	confirmed := false
	f.server.Around(api.MethodFilesWrite, func(was clienttest.Answer) clienttest.Answer {
		return func(raw json.RawMessage) (any, string) {
			if p := decode[api.FilesWrite](raw); p.Sudo && f.sudo.open && !confirmed {
				return api.SudoShared{Question: "q", Total: 7, Folders: []api.SharedFolder{
					{Path: "/work", Reason: api.SharedEveryone}, {Path: "/work/demo", Reason: api.SharedGroup, Name: "staff"},
					{Path: "/work/demo/bob", Reason: api.SharedOwner, Name: "bob"}, {Path: "/tmp", Reason: api.SharedEntry, Name: "eve"},
					{Path: "/mnt", Reason: api.SharedUnknown}, {Path: "/more", Reason: api.SharedEveryone},
				}}, api.CodeSudoShared
			}
			return was(raw)
		}
	})
	f.server.Answer(api.MethodSudoConfirm, func(raw json.RawMessage) (any, string) {
		confirmed = decode[api.SudoConfirm](raw).Question == "q"
		return nil, ""
	})
	f.open("hosts")
	f.click("Edit")
	f.type_("x")
	return f
}

func (f *sudoFixture) savedAs(want string) {
	f.t.Helper()
	if got := f.sudo.d.files[key(f.sudo.d.root, "hosts")].Text; got != want {
		f.t.Errorf("the file holds %q, want %q", got, want)
	}
}

func TestSavingInASharedFolderAsksOnce(t *testing.T) {
	f := inShared(t)
	f.press(save)
	f.enterSecret(typed)
	f.see("Use sudo in a shared folder?", "Machine: this machine", "and 2 more")
	f.snapshot("sudo_shared")
	f.savedAs("listen 8080\n")
	f.click("Go on")
	f.see("Saved.")
	f.savedAs("xlisten 8080\n")
	f.type_("y")
	f.press(save)
	f.see("Saved.")
	f.gone("shared folder")
	if got := f.sent(api.MethodSudoConfirm); !slices.Equal(got, []string{`{"question":"q"}`}) {
		t.Errorf("answered %v", got)
	}
}

// Cancel is what enter chooses.
func TestGivingUpInASharedFolder(t *testing.T) {
	f := inShared(t)
	f.press(save)
	f.enterSecret(typed)
	f.press(enter)
	f.gone("shared folder")
	f.see("Could not save: others may write in /work", "xlisten 8080")
	f.savedAs("listen 8080\n")
	if got := f.sent(api.MethodSudoConfirm); len(got) != 0 {
		t.Errorf("answered %v", got)
	}
}

func TestSharedFoldersWithoutTheQuestion(t *testing.T) {
	f := inShared(t)
	f.side.SudoAskShared = func() bool { return false }
	f.press(save)
	f.enterSecret(typed)
	f.see("Saved.")
	f.savedAs("xlisten 8080\n")
}
