package files

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
)

// pretended is a way to a machine with Windows in memory.
type pretended struct{ *memfs.FS }

func (p *pretended) Path(rel string) (string, error) {
	if strings.HasPrefix(rel, "..") {
		return "", ErrOutside
	}
	return "/work/" + rel, nil
}

// watched calls set before each change of an entry.
type watched struct {
	PermissionsWay
	set func(name string)
}

func (w watched) SetSecurity(ctx context.Context, name string, was, now fsys.Security) error {
	w.set(name)
	return w.PermissionsWay.SetSecurity(ctx, name, was, now)
}

// pretend has "top" with files, a folder, links and something outside of it.
func pretend(t *testing.T) *pretended {
	t.Helper()
	p := &pretended{memfs.New()}
	p.Windows = true
	ctx := t.Context()
	var errs []error
	for _, dir := range []string{"/work", "/work/top", "/work/top/sub", "/work/out"} {
		errs = append(errs, p.Mkdir(ctx, dir, 0o755))
	}
	for _, file := range []string{"/work/top/one", "/work/top/sub/deep", "/work/out/kept"} {
		errs = append(errs, p.Create(ctx, file, 0o644, strings.NewReader("x")))
	}
	errs = append(errs, p.Symlink(ctx, "/work/out", "/work/top/way"), p.Symlink(ctx, "/work/out/kept", "/work/top/link"))
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	return p
}

// seenNow is what a window would show of rels.
func seenNow(t *testing.T, way PermissionsWay, rels ...string) (out []SeenEntry) {
	t.Helper()
	all, _, err := ReadSecurity(t.Context(), way, rels)
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range all {
		if e.Err != nil {
			t.Fatal(rels[i], e.Err)
		}
		out = append(out, SeenEntry{rels[i], e.Revision})
	}
	return out
}

func secure(t *testing.T, way PermissionsWay, o SecurityOrder) []Untransferred {
	t.Helper()
	left, err := ChangeSecurity(t.Context(), way, o, func(TransferState) {})
	if err != nil {
		t.Fatal(err)
	}
	return left
}

// entriesOf writes the entries that rel has for sid, such as "inherited deny full".
func entriesOf(t *testing.T, way PermissionsWay, rel, sid string) string {
	t.Helper()
	all, _, err := ReadSecurity(t.Context(), way, []string{rel})
	if err != nil || all[0].Err != nil {
		t.Fatal(rel, err, all[0].Err)
	}
	var out []string
	for _, e := range all[0].Entries {
		if e.SID != sid {
			continue
		}
		text := map[winacl.Level]string{winacl.Read: "read", winacl.Modify: "modify", winacl.Full: "full"}[e.Level()]
		if e.Deny {
			text = "deny " + text
		}
		if e.Inherited {
			text = "inherited " + text
		}
		out = append(out, text)
	}
	return strings.Join(out, ", ")
}

func wantEntries(t *testing.T, way PermissionsWay, sid string, want map[string]string) {
	t.Helper()
	for rel, text := range want {
		if got := entriesOf(t, way, rel, sid); got != text {
			t.Errorf("%s has %q for it, want %q", rel, got, text)
		}
	}
}

func readable(level winacl.Level, deny bool) winacl.Entry {
	return winacl.Entry{SID: memfs.Users, Deny: deny, Mask: level.Mask(deny), Scope: winacl.Everything}
}

func TestReadSecurity(t *testing.T) {
	p := pretend(t)
	all, names, err := ReadSecurity(t.Context(), p, []string{"top", "../out", "top/one", "top/link", "top/none"})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []Kind{KindDir, "", KindFile, KindLink, ""} {
		if want != "" && (all[i].Kind != want || all[i].Err != nil || all[i].Revision == "" || len(all[i].Entries) == 0) {
			t.Errorf("%d is %+v", i, all[i])
		}
	}
	if !errors.Is(all[1].Err, ErrOutside) || !errors.Is(all[4].Err, fs.ErrNotExist) {
		t.Error(all[1].Err, all[4].Err)
	}
	if names[memfs.User] != `HOST\user` {
		t.Errorf("%+v", names)
	}
	if again := seenNow(t, p, "top/one"); again[0].Revision != all[2].Revision || all[0].Revision == all[2].Revision {
		t.Error("the revision does not follow the state")
	}
}

func TestChangeSecurityOfEntries(t *testing.T) {
	p := pretend(t)
	o := SecurityOrder{Entries: seenNow(t, p, "top/one"), Change: winacl.Change{Set: fsys.HiddenEntry, Owner: memfs.Other, Add: []winacl.Entry{readable(winacl.Read, false)}}}
	if left := secure(t, p, o); len(left) > 0 {
		t.Errorf("%+v", left)
	}
	is, _, _ := ReadSecurity(t.Context(), p, []string{"top/one"})
	if s := is[0].Security; s.Attributes != fsys.HiddenEntry || s.Owner != memfs.Other || s.Protected {
		t.Errorf("%+v", s)
	}
	wantEntries(t, p, memfs.Users, map[string]string{"top/one": "read", "top": "", "top/sub": ""})

	// As the client names an entry to replace it.
	raw := AccessBytes(is[0].Security)
	if len(raw) != len(is[0].Entries) {
		t.Fatalf("%d entries, but %d in bytes", len(is[0].Entries), len(raw))
	}
	at := slices.IndexFunc(is[0].Entries, func(e winacl.Entry) bool { return e.SID == memfs.Users })
	old, err := AccessEntry(raw[at])
	if err != nil {
		t.Fatal(err)
	}
	o = SecurityOrder{Entries: seenNow(t, p, "top/one"), Change: winacl.Change{Clear: fsys.HiddenEntry, Remove: []winacl.Entry{old}, Add: []winacl.Entry{readable(winacl.Full, true)}, Inherit: winacl.OffCopy}}
	if left := secure(t, p, o); len(left) > 0 {
		t.Errorf("%+v", left)
	}
	wantEntries(t, p, memfs.Users, map[string]string{"top/one": "deny full"})
	wantEntries(t, p, memfs.System, map[string]string{"top/one": "full", "top": "inherited full"})
	for _, bad := range [][]byte{nil, raw[at][:len(raw[at])-1], make([]byte, 1<<16)} {
		if _, err := AccessEntry(bad); err == nil {
			t.Errorf("%d bytes are an entry", len(bad))
		}
	}
}

func TestChangeSecurityPassesOn(t *testing.T) {
	p := pretend(t)
	shut := SecurityOrder{Entries: seenNow(t, p, "top/sub"), Change: winacl.Change{Inherit: winacl.OffCopy}}
	add := winacl.Change{Set: fsys.ReadOnly, Add: []winacl.Entry{readable(winacl.Read, false)}}
	if left := secure(t, p, shut); len(left) > 0 {
		t.Fatalf("%+v", left)
	}
	// Both are chosen: the first one changes the second.
	if left := secure(t, p, SecurityOrder{Entries: seenNow(t, p, "top", "top/one"), Change: add}); len(left) > 0 {
		t.Errorf("%+v", left)
	}
	wantEntries(t, p, memfs.Users, map[string]string{"top": "read", "top/one": "read, inherited read", "top/sub": "", "top/sub/deep": "", "out": "", "top/way": "", "top/link": ""})

	var last TransferState
	left, err := ChangeSecurity(t.Context(), p, SecurityOrder{Entries: seenNow(t, p, "top"), Inside: true, Change: add}, func(s TransferState) { last = s })
	if err != nil || len(left) > 0 || last.Done.Entries != 4 || last.All.Entries != 4 {
		t.Errorf("%+v %v %+v", left, err, last)
	}
	wantEntries(t, p, memfs.Users, map[string]string{"top/sub": "read", "top/sub/deep": "inherited read", "out": "", "out/kept": "", "top/way": "", "top/link": ""})
}

func TestChangeSecurityOfALinkItself(t *testing.T) {
	p := pretend(t)
	o := SecurityOrder{Entries: seenNow(t, p, "top/way", "top/link"), Inside: true, Change: winacl.Change{Set: fsys.HiddenEntry, Add: []winacl.Entry{readable(winacl.Read, false)}}}
	if left := secure(t, p, o); len(left) > 0 {
		t.Errorf("%+v", left)
	}
	wantEntries(t, p, memfs.Users, map[string]string{"top/way": "read", "top/link": "read", "out": "", "out/kept": ""})
	if is, _, _ := ReadSecurity(t.Context(), p, []string{"top/way", "out"}); is[0].Kind != KindLink || is[0].Security.Attributes == 0 || is[1].Security.Attributes != 0 {
		t.Errorf("%+v", is)
	}
}

func TestChangeSecurityLeavesWhatChangedSince(t *testing.T) {
	p := pretend(t)
	seen := seenNow(t, p, "top", "out/kept")
	hide := winacl.Change{Set: fsys.HiddenEntry}
	if left := secure(t, p, SecurityOrder{Entries: seen[:1], Change: hide}); len(left) > 0 {
		t.Fatalf("%+v", left)
	}
	late := SecurityOrder{Entries: seen, Inside: true, Change: winacl.Change{Add: []winacl.Entry{readable(winacl.Read, false)}}}
	if left := secure(t, p, late); len(left) != 1 || left[0].Path != "top" || !errors.Is(left[0].Err, ErrSince) {
		t.Errorf("%+v", left)
	}
	wantEntries(t, p, memfs.Users, map[string]string{"top": "", "top/one": "", "top/sub/deep": "", "out/kept": "read"})

	// Between the look of the kit and its change.
	o := SecurityOrder{Entries: seenNow(t, p, "top/one"), Change: winacl.Change{Set: fsys.SystemEntry}}
	meanwhile := watched{p, func(name string) {
		was, _ := p.Security(t.Context(), name)
		now := was
		now.Owner = memfs.Other
		_ = p.SetSecurity(t.Context(), name, was, now)
	}}
	if left := secure(t, meanwhile, o); len(left) != 1 || left[0].Path != "top/one" {
		t.Errorf("%+v", left)
	}
	if is, _, _ := ReadSecurity(t.Context(), p, []string{"top/one"}); is[0].Security.Attributes != 0 {
		t.Errorf("%+v", is)
	}
}

func TestChangeSecurityStops(t *testing.T) {
	p := pretend(t)
	ctx, stop := context.WithCancel(t.Context())
	_, err := ChangeSecurity(ctx, watched{p, func(string) { stop() }}, SecurityOrder{Entries: seenNow(t, p, "top"), Inside: true, Change: winacl.Change{Set: fsys.HiddenEntry}}, func(TransferState) {})
	if !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if is, _, _ := ReadSecurity(t.Context(), p, []string{"top/sub/deep"}); is[0].Security.Attributes != 0 {
		t.Error("went on after the stop")
	}
}
