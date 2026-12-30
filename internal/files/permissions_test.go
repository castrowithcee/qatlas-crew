//go:build !windows

package files

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fileops"
	"github.com/castrowithcee/qatlas-kit/fsys"
)

// opensshService is the service that sudo starts, here with the rights of the test. It is "" where there is none.
func opensshService() string {
	for _, name := range []string{"/usr/lib/openssh/sftp-server", "/usr/libexec/sftp-server", "/usr/libexec/openssh/sftp-server"} {
		if _, err := os.Stat(name); err == nil {
			return name
		}
	}
	return ""
}

type spoken struct {
	io.Reader
	io.WriteCloser
}

func openssh(t *testing.T, name string) *Elevated {
	t.Helper()
	cmd := exec.Command(name)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close(); _ = cmd.Wait() })
	e, err := NewElevated(spoken{out, in})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func elevatedAt(t *testing.T, e *Elevated, dir string) *ElevatedAccess {
	t.Helper()
	a, err := e.Access(t.Context(), dir, false)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// ways runs a test for each way a change reaches the files.
func ways(t *testing.T, test func(t *testing.T, way func(dir string) PermissionsWay)) {
	t.Run("own", func(t *testing.T) {
		test(t, func(dir string) PermissionsWay {
			tree, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = tree.Close() })
			a, err := tree.Access(t.Context(), false)
			if err != nil {
				t.Fatal(err)
			}
			return a
		})
	})
	t.Run("elevated", func(t *testing.T) {
		e, _ := service(t)
		test(t, func(dir string) PermissionsWay { return elevatedAt(t, e, dir) })
	})
	t.Run("openssh", func(t *testing.T) {
		name := opensshService()
		if name == "" {
			t.Skip("no SFTP service of OpenSSH")
		}
		e := openssh(t, name)
		test(t, func(dir string) PermissionsWay { return elevatedAt(t, e, dir) })
	})
}

// permitted returns a folder with "top" that holds files, a folder, links and something outside of it.
func permitted(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	if err := errors.Join(
		os.MkdirAll(at("top/sub"), 0o755), os.Mkdir(at("out"), 0o755),
		os.WriteFile(at("top/run"), nil, 0o600), os.WriteFile(at("top/sub/text"), nil, 0o600),
		os.WriteFile(at("out/file"), nil, 0o600), os.Mkdir(at("out/deep"), 0o755),
		os.Symlink("../out/file", at("top/link")), os.Symlink("../../out", at("top/sub/away")),
		os.Chmod(at("top"), 0o755|os.ModeSetgid), os.Chmod(at("top/sub"), 0o755|os.ModeSticky),
		os.Chmod(at("top/run"), 0o755|os.ModeSetuid|os.ModeSetgid),
	); err != nil {
		t.Fatal(err)
	}
	return dir
}

func wantRights(t *testing.T, dir string, want map[string]fs.FileMode) {
	t.Helper()
	for name, mode := range want {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err != nil {
			t.Error(err)
			continue
		}
		if got := info.Mode() & fileops.Rights; got != mode {
			t.Errorf("%s has %v, want %v", name, got, mode)
		}
	}
}

func order(paths ...string) PermissionsOrder { return PermissionsOrder{Paths: paths, UID: -1, GID: -1} }

func quiet(TransferState) {}

func TestChangePermissions(t *testing.T) {
	ways(t, func(t *testing.T, way func(string) PermissionsWay) {
		dir := permitted(t)
		o := order("top/run", "out/file")
		o.Files = fileops.ModeChange{Set: 0o040, Clear: 0o001}
		if left, err := ChangePermissions(t.Context(), way(dir), o, quiet); err != nil || len(left) > 0 {
			t.Fatal(left, err)
		}
		wantRights(t, dir, map[string]fs.FileMode{"top/run": 0o754 | fs.ModeSetuid | fs.ModeSetgid, "out/file": 0o640})
	})
}

func TestChangePermissionsInside(t *testing.T) {
	ways(t, func(t *testing.T, way func(string) PermissionsWay) {
		dir := permitted(t)
		o := order("top", "top/link")
		o.Inside, o.Folders, o.Files = true, fileops.ModeChange{Clear: 0o007}, fileops.ModeChange{Set: 0o040, Clear: 0o007}
		var last TransferState
		left, err := ChangePermissions(t.Context(), way(dir), o, func(s TransferState) { last = s })
		if err != nil || len(left) > 0 {
			t.Fatal(left, err)
		}
		if last.Done.Entries != 4 || last.All.Entries != 4 {
			t.Errorf("counted %+v", last)
		}
		wantRights(t, dir, map[string]fs.FileMode{
			"top": 0o750 | fs.ModeSetgid, "top/sub": 0o750 | fs.ModeSticky, "top/sub/text": 0o640,
			"top/run": 0o750 | fs.ModeSetuid | fs.ModeSetgid,
			"out":     0o755, "out/file": 0o600, "out/deep": 0o755, // behind links
		})
	})
}

// Something puts a link in the place of an entry, or of a folder on the way, while the change runs. Each call of the
// kit is tried as the moment.
func TestChangePermissionsFollowsNoNewLink(t *testing.T) {
	ways(t, func(t *testing.T, way func(string) PermissionsWay) {
		for _, swapped := range []string{"top/sub", "top/sub/text"} {
			for moment := 1; moment <= 12; moment++ {
				dir := permitted(t)
				if err := os.WriteFile(filepath.Join(dir, "out/text"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
				w, calls := way(dir), 0
				setFault(t, func(step string) error {
					if step != "kit call" {
						return nil
					}
					if calls++; calls == moment {
						name := filepath.Join(dir, swapped)
						target := filepath.Join(dir, "out")
						if swapped != "top/sub" {
							target = filepath.Join(target, "text")
						}
						target, err := filepath.Rel(filepath.Dir(name), target) // which stays below the root
						if err := errors.Join(err, os.Rename(name, filepath.Join(dir, "was")), os.Symlink(target, name)); err != nil {
							t.Error(err)
						}
					}
					return nil
				})
				o := order("top/sub/text")
				o.Files = fileops.ModeChange{Set: 0o044}
				_, _ = ChangePermissions(t.Context(), w, o, quiet)
				wantRights(t, dir, map[string]fs.FileMode{"out": 0o755, "out/text": 0o600, "out/file": 0o600})
			}
		}
	})
}

func TestChangePermissionsLeavesNoFolder(t *testing.T) {
	ways(t, func(t *testing.T, way func(string) PermissionsWay) {
		dir := permitted(t)
		w := way(filepath.Join(dir, "top"))
		for rel, want := range map[string]error{"": ErrRoot, "../out/file": ErrOutside, "sub/away/file": ErrLink, "none": fs.ErrNotExist} {
			o := order(rel)
			o.Files.Set = 0o044
			left, err := ChangePermissions(t.Context(), w, o, quiet)
			if err != nil || len(left) != 1 || !errors.Is(left[0].Err, want) || left[0].Path != rel {
				t.Errorf("%q: %v, %v", rel, left, err)
			}
		}
		for _, name := range []string{dir + "/out/file", dir + "/top/../out/file", dir + "/top", "/etc/hosts"} {
			if err := w.Chmod(t.Context(), name, 0o777); err == nil {
				t.Errorf("%s was changed", name)
			}
		}
		wantRights(t, dir, map[string]fs.FileMode{"out/file": 0o600})
	})
}

func TestChangePermissionsStops(t *testing.T) {
	ways(t, func(t *testing.T, way func(string) PermissionsWay) {
		dir := permitted(t)
		ctx, stop := context.WithCancel(t.Context())
		stop()
		o := order("top")
		o.Inside, o.Folders.Clear = true, 0o007
		if _, err := ChangePermissions(ctx, way(dir), o, quiet); !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
		wantRights(t, dir, map[string]fs.FileMode{"top": 0o755 | fs.ModeSetgid})
	})
}

func TestChangeOwner(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may do all of it")
	}
	ways(t, func(t *testing.T, way func(string) PermissionsWay) {
		dir := permitted(t)
		o := order("top")
		o.UID, o.Folders.Clear = 0, 0o007
		left, err := ChangePermissions(t.Context(), way(dir), o, quiet)
		if err != nil || len(left) != 1 || !errors.Is(left[0].Err, fs.ErrPermission) {
			t.Errorf("%v, %v", left, err)
		}
		wantRights(t, dir, map[string]fs.FileMode{"top": 0o755 | fs.ModeSetgid})

		groups, _ := os.Getgroups()
		i := slices.IndexFunc(groups, func(g int) bool { return g != os.Getegid() })
		if i < 0 {
			t.Skip("the user is in one group only")
		}
		o = order("top/run")
		o.GID = groups[i]
		if left, err := ChangePermissions(t.Context(), way(dir), o, quiet); err != nil || len(left) > 0 {
			t.Fatal(left, err)
		}
		info, err := os.Stat(filepath.Join(dir, "top/run"))
		if err != nil || infoOf("run", info).GID != groups[i] {
			t.Errorf("%+v, %v", info, err)
		}
		wantRights(t, dir, map[string]fs.FileMode{"top/run": 0o755 | fs.ModeSetuid | fs.ModeSetgid})
	})
}

// forgetful takes the special bits away with a new owner, as systems do, right before a stop.
type forgetful struct {
	*Access
	stop func()
}

func (f forgetful) Chown(ctx context.Context, name string, _, _ int) error {
	defer f.stop()
	info, err := f.Lstat(ctx, name)
	if err != nil {
		return err
	}
	return f.Access.Chmod(ctx, name, info.Mode.Perm())
}

func TestSpecialBitsOutliveAStop(t *testing.T) {
	dir := permitted(t)
	tree, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()
	a, err := tree.Access(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	o := order("top/run")
	o.UID = os.Geteuid() + 1
	if _, err := ChangePermissions(ctx, forgetful{a, stop}, o, quiet); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	wantRights(t, dir, map[string]fs.FileMode{"top/run": 0o755 | fs.ModeSetuid | fs.ModeSetgid})

	stranger := bitKeeper{FS: a, groups: []int{-7}}
	at, err := a.Path("top/run")
	if err != nil {
		t.Fatal(err)
	}
	if err := stranger.Chmod(t.Context(), at, 0o700|fs.ModeSetgid); !errors.Is(err, fsys.ErrPermission) {
		t.Errorf("the system would drop the setgid bit: %v", err)
	}
	wantRights(t, dir, map[string]fs.FileMode{"top/run": 0o755 | fs.ModeSetuid | fs.ModeSetgid})
}

func TestElevatedAccessAfterItsEnd(t *testing.T) {
	e, stream := service(t)
	dir := permitted(t)
	way := elevatedAt(t, e, dir)
	stream.Close()
	e.Wait()
	o := order("top/run")
	o.Files.Set = 0o040
	if _, err := ChangePermissions(t.Context(), way, o, quiet); !errors.Is(err, ErrEnded) {
		t.Errorf("got %v", err)
	}
	if _, err := e.Access(t.Context(), dir, false); !errors.Is(err, ErrEnded) {
		t.Errorf("got %v", err)
	}
}

// Both clients of the one service work at the same time.
func TestElevatedServesBothClients(t *testing.T) {
	e, _ := service(t)
	dir := permitted(t)
	way, done := elevatedAt(t, e, dir), make(chan error)
	go func() {
		o := order("top")
		o.Inside, o.Folders.Set = true, 0o020
		var err error
		for range 50 {
			if left, failed := ChangePermissions(context.Background(), way, o, quiet); failed != nil || len(left) > 0 {
				err = errors.Join(errors.New("not changed"), failed)
			}
		}
		done <- err
	}()
	for range 200 {
		if _, err := e.Read(dir, "top/sub/text"); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func TestPermissions(t *testing.T) {
	dir := permitted(t)
	tree, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()
	is, err := tree.Permissions("top/run")
	if err != nil || is.Kind != KindFile || !is.Own || is.Mode != 0o755|fs.ModeSetuid|fs.ModeSetgid || is.Owner == "" || is.Group == "" {
		t.Errorf("%+v, %v", is, err)
	}
	if id, ok := UserID(is.Owner); !ok || id != os.Geteuid() {
		t.Errorf("%q is %d, %v", is.Owner, id, ok)
	}
	if is, err := tree.Permissions("top/link"); err != nil || is.Kind != KindLink {
		t.Errorf("%+v, %v", is, err)
	}
}

func TestAccounts(t *testing.T) {
	for typed, want := range map[string]int{"12345": 12345, "0": 0, "4294967295": -1, "-1": -1, "nobody-has-this": -1} {
		if id, ok := GroupID(typed); ok != (want >= 0) || ok && id != want {
			t.Errorf("%q is %d, %v", typed, id, ok)
		}
	}
	users, groups, err := Accounts(t.Context())
	if err != nil || !slices.Contains(users, "root") || len(groups) == 0 {
		t.Errorf("%d users, %d groups, %v", len(users), len(groups), err)
	}
}
