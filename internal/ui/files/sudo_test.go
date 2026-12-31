package files

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const typed, mistyped = "hunter-moon", "hunter-sun"

// fakeSudo imitates the sudo of a server: main.go can be read and written with it only, hosts is readable by all
// but written by root only. Like disk it is only touched between answers.
type fakeSudo struct {
	d          *disk
	keep       string
	open       bool
	noPassword bool
}

func sudoDisk() *disk {
	d := demo()
	d.folders[key(d.root, "")] = []api.FileEntry{
		{Name: "secret.conf", Kind: api.FileKindFile, Size: 12, Owner: "root"},
		{Name: "hosts", Kind: api.FileKindFile, Size: 12, Owner: "root"},
		file("main.go"),
	}
	secret := text("listen 8080\n")
	secret.Owner = "root"
	d.files[key(d.root, "secret.conf")], d.files[key(d.root, "hosts")] = secret, secret
	return d
}

func (s *fakeSudo) start(raw json.RawMessage) (any, string) {
	s.keep, s.open = decode[api.SudoStart](raw).Keep, false
	if s.noPassword {
		return api.SudoState{Status: api.SudoAsksConsent, Keep: s.keep}, ""
	}
	return api.SudoState{Status: api.SudoAsksPassword, Keep: s.keep}, ""
}

func (s *fakeSudo) answer(raw json.RawMessage) (any, string) {
	p := decode[api.SudoAnswer](raw)
	if !s.noPassword && string(p.Password) != typed {
		return api.SudoState{Status: api.SudoAsksPassword, Again: true, Keep: s.keep}, ""
	}
	s.open = true
	return s.state(), ""
}

func (s *fakeSudo) state() api.SudoState {
	if !s.open {
		return api.SudoState{Status: api.SudoClosed}
	}
	left := map[string]time.Duration{api.SudoOnce: time.Minute, api.SudoFiveMinutes: 5 * time.Minute,
		api.SudoFifteenMinutes: 15 * time.Minute}[s.keep]
	return api.SudoState{Status: api.SudoOpen, Keep: s.keep, LeftMS: left.Milliseconds()}
}

// refuse says why a request may not be done without sudo, "" if it may.
func (s *fakeSudo) refuse(sudo bool) string {
	switch {
	case !sudo:
		return api.CodeNoRights
	case !s.open:
		return api.CodeSudoClosed
	}
	if s.keep == api.SudoOnce {
		s.open = false
	}
	return ""
}

func (s *fakeSudo) read(raw json.RawMessage) (any, string) {
	p := decode[api.FilesRead](raw)
	if p.Path != "secret.conf" {
		return s.d.read(raw)
	}
	if code := s.refuse(p.Sudo); code != "" {
		return nil, code
	}
	out, code := s.d.read(raw)
	content := out.(api.FileContent)
	content.Sudo = true
	return content, code
}

func (s *fakeSudo) write(raw json.RawMessage) (any, string) {
	p := decode[api.FilesWrite](raw)
	if p.Path == "secret.conf" || p.Path == "hosts" {
		if code := s.refuse(p.Sudo); code != "" {
			return nil, code
		}
	}
	return s.d.write(raw)
}

type sudoFixture struct {
	*fixture
	sudo  *fakeSudo
	clock time.Time
	got   []clienttest.Request
}

func sudoOpened(t *testing.T, keep string, noPassword bool) *sudoFixture {
	t.Helper()
	return sudoOn(t, sudoDisk(), 24, keep, noPassword)
}

// sudoOn is sudoOpened with another disk and height.
func sudoOn(t *testing.T, d *disk, height int, keep string, noPassword bool, lacks ...string) *sudoFixture {
	t.Helper()
	f := &sudoFixture{fixture: start(t, 90, height, d, lacks...), sudo: &fakeSudo{d: d, noPassword: noPassword}, clock: time.Unix(1000, 0)}
	f.server.Answer(api.MethodSudoStart, f.sudo.start)
	f.server.Answer(api.MethodSudoAnswer, f.sudo.answer)
	f.server.Answer(api.MethodSudoState, func(json.RawMessage) (any, string) { return f.sudo.state(), "" })
	f.server.Answer(api.MethodSudoStop, func(json.RawMessage) (any, string) { f.sudo.open = false; return nil, "" })
	f.server.Answer(api.MethodFilesRead, f.sudo.read)
	f.server.Answer(api.MethodFilesWrite, f.sudo.write)
	f.client.Sudo.Now = func() time.Time { return f.clock }
	f.side.SudoKeep = func() string { return keep }
	f.listed()
	return f
}

// sent are the requests of method since the test began.
func (f *sudoFixture) sent(method string) (out []string) {
	f.settle()
	f.got = append(f.got, f.server.Requests()...)
	for _, r := range f.got {
		if r.Method == method {
			out = append(out, r.Params)
		}
	}
	return out
}

func (f *sudoFixture) enterSecret(s string) {
	f.t.Helper()
	f.type_(s)
	f.press(enter)
}

func TestOpeningWithSudo(t *testing.T) {
	f := sudoOpened(t, api.SudoFiveMinutes, false)
	f.see("root")
	f.open("secret.conf")
	f.see("Password for sudo", "File: /work/demo/secret.conf", "Machine: this machine", "for 5 minutes")
	f.snapshot("sudo_ask")
	f.enterSecret(mistyped)
	f.see("Wrong password, try again.")
	f.type_(typed)
	f.see(strings.Repeat("•", len(typed)))
	f.gone(typed)
	f.press(enter)
	f.see("listen 8080", "Belongs to root.", "Sudo is open for 5 more minutes.", "End sudo")

	f.click("Edit")
	f.see("Only sudo can read it, no draft is kept.")
	f.type_("x")
	f.pause()
	f.snapshot("sudo_editor")
	f.press(save)
	f.see("Saved.")
	if got := f.sent(api.MethodDraftWrite); len(got) != 0 {
		t.Errorf("a draft was sent: %v", got)
	}
	if got := f.sent(api.MethodDraftRead); len(got) != 0 {
		t.Errorf("a draft was read: %v", got)
	}
	writes := f.sent(api.MethodFilesWrite)
	if len(writes) != 1 || !strings.Contains(writes[0], `"sudo":true`) {
		t.Errorf("wrote %v", writes)
	}
	if got := f.sent(api.MethodFilesEdit); len(got) != 0 {
		t.Errorf("an external editor was asked for: %v", got)
	}
}

func TestGivingUpOpening(t *testing.T) {
	f := sudoOpened(t, api.SudoFiveMinutes, false)
	f.open("secret.conf")
	f.type_("abc")
	f.press(esc)
	f.gone("Password for sudo")
	f.see("Could not read the file")
	if len(f.sent(api.MethodSudoStop)) != 1 {
		t.Error("the question was not given up")
	}
	f.refresh()
	f.gone("Password for sudo")
}

func TestSavingAsksAndKeepsTheText(t *testing.T) {
	f := sudoOpened(t, api.SudoFifteenMinutes, false)
	f.open("hosts")
	f.click("Edit")
	f.type_("x")
	f.press(save)
	f.see("Password for sudo", "for 15 minutes")
	f.click("Cancel")
	f.see("Not saved", "xlisten 8080")
	f.press(save)
	f.enterSecret(mistyped)
	f.click("Cancel")
	f.see("xlisten 8080")
	f.press(save)
	f.enterSecret(typed)
	f.see("Saved.")
	if got := f.sudo.d.files[key(f.sudo.d.root, "hosts")].Text; got != "xlisten 8080\n" {
		t.Errorf("the file holds %q", got)
	}
}

func TestSudoEndsInTimeAndOnDemand(t *testing.T) {
	f := sudoOpened(t, api.SudoFiveMinutes, false)
	f.open("secret.conf")
	f.enterSecret(typed)
	f.clock = f.clock.Add(6 * time.Minute)
	f.sudo.open = false
	f.sent(api.MethodFilesRead)
	f.got = nil
	f.refresh()
	f.gone("Sudo is open", "Password for sudo")
	f.see("listen 8080")
	if got := f.sent(api.MethodFilesRead); len(got) != 0 {
		t.Errorf("read without sudo: %v", got)
	}

	f.click("Use sudo")
	f.enterSecret(typed)
	f.see("Sudo is open", "listen 8080")
	f.sudo.open = false // the server ended it on its own
	f.refresh()
	f.see("Use sudo", "listen 8080")
	f.click("Use sudo")
	f.enterSecret(typed)
	f.press(ctrl('l')) // no key ends sudo
	f.see("Sudo is open")
	f.click("End sudo")
	f.gone("Sudo is open")
	f.press(tea.Key{Code: 'u', Text: "u"})
	f.enterSecret(typed)
	f.listed() // which can end it too
	f.see("Sudo is open")
	f.click("End sudo")
	f.gone("Sudo is open")
	if got := len(f.sent(api.MethodSudoStop)); got != 2 {
		t.Errorf("stopped %d times", got)
	}
}

func TestSudoOnce(t *testing.T) {
	f := sudoOpened(t, api.SudoOnce, false)
	f.open("secret.conf")
	f.see("for this only")
	f.enterSecret(typed)
	f.see("listen 8080")
	f.gone("Sudo is open")
	f.click("Edit")
	f.type_("x")
	f.refresh()
	f.gone("Password for sudo", "Could not")
	f.press(save)
	f.enterSecret(typed)
	f.see("Saved.")
}

func TestSudoWithoutPassword(t *testing.T) {
	f := sudoOpened(t, api.SudoConnection, true)
	f.open("secret.conf")
	f.see("Use sudo?", "sudo needs no password here.")
	f.press(enter)
	f.see("listen 8080", "Sudo is open until you disconnect.")
	if got := f.sent(api.MethodSudoAnswer); !slices.Equal(got, []string{`{"password":""}`}) {
		t.Errorf("answered %v", got)
	}
}

func TestEditingFromTheListAndPasting(t *testing.T) {
	f := sudoOpened(t, api.SudoOnce, false)
	f.click("secret.conf")
	f.more("Edit")
	f.send(tea.PasteMsg{Content: typed + "\n"})
	f.press(enter)
	f.see("Only sudo can read it", "listen 8080")
	f.gone(typed, "Password for sudo")
}

func TestNewConnectionForgetsSudo(t *testing.T) {
	f := sudoOpened(t, api.SudoFiveMinutes, false)
	f.open("secret.conf")
	f.enterSecret(typed)
	f.see("Sudo is open")
	_, conn := clienttest.Start(t, func(s *state.Session) { s.NewSpace("demo", "") })
	next, err := client.Attach(conn, api.Size{Cols: 80, Rows: 24}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(next.Close)
	file := f.file()
	file.Reconnect(next)
	if out, _ := file.View(90, 24, true); strings.Contains(out, "Sudo is open") || !strings.Contains(out, "listen") {
		t.Errorf("shows\n%s", out)
	}
}
