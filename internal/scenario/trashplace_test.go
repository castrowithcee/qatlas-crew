package scenario

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// trashFolder starts the name of each folder of the scenario, which is how its entries of the Recycle Bin are told
// from all others.
const trashFolder = "qctrash-"

// trashScenario is a server in a throwaway account and a connection to it.
type trashScenario struct {
	t      *testing.T
	m      *machine
	c      *client
	spaces int
}

// trashPlace is a folder with files and the trash that takes them.
type trashPlace struct {
	name, work string
	// binned returns where the trash on the disk holds what was at origin.
	binned func(t *testing.T, origin string) []string
}

func newTrashScenario(t *testing.T) *trashScenario {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Fatal(envTrash + " is set, but the scenario knows only Linux and Windows")
	}
	if os.Getenv("QCREW_BIN") == "" {
		t.Fatal("QCREW_BIN is not set")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(program(t))
	if err != nil {
		t.Fatal(err)
	}
	s := &trashScenario{t: t, m: newMachine(t, b)}
	s.m.env = append(s.m.env, "XDG_DATA_HOME=") // the trash is below the home of the machine
	return s
}

// places makes the folders and file systems, then starts the server and connects. The cleanups run in reverse: the
// server ends before what it uses goes.
func (s *trashScenario) places() []trashPlace {
	t := s.t
	t.Helper()
	var out []trashPlace
	if runtime.GOOS == "windows" {
		out = []trashPlace{recycleBinPlace(t, s.work(s.m.root))}
	} else {
		data := filepath.Join(s.m.root, ".local", "share", "Trash")
		out = []trashPlace{{"home", s.work(s.m.root), freedesktopBin(data, "")}, s.volume("volume", false),
			s.volume("volume with a shared trash", true)}
	}
	t.Cleanup(func() {
		if t.Failed() {
			log, _ := os.ReadFile(filepath.Join(s.m.root, "crew", "logs", "default.log"))
			t.Logf("log of the server:\n%s", log)
		}
		ctx, cancel := context.WithTimeout(context.Background(), deadline)
		defer cancel()
		stop := exec.CommandContext(ctx, s.m.program(), "session", "stop")
		stop.Env, stop.Dir = s.m.env, s.m.root
		_ = stop.Run() // fails if the scenario has stopped it
	})
	s.m.startServer()
	bridge := exec.Command(s.m.program(), "remote-bridge", "default")
	bridge.Env, bridge.Dir = s.m.env, s.m.root
	s.c = dial(func() *testing.T { return s.t }, bridge, proto.CapFilesUndo, proto.CapFilesTrash)
	return out
}

func (s *trashScenario) work(below string) string {
	s.t.Helper()
	dir := filepath.Join(below, trashFolder+rand.Text()[:8])
	if err := os.Mkdir(dir, 0o700); err != nil {
		s.t.Fatal(err)
	}
	return dir
}

// volume mounts a file system of its own. With shared it has the trash that an administrator makes for all users.
func (s *trashScenario) volume(name string, shared bool) trashPlace {
	t := s.t
	t.Helper()
	top := filepath.Join(s.m.root, strings.ReplaceAll(name, " ", "-"))
	if err := os.Mkdir(top, 0o700); err != nil {
		t.Fatal(err)
	}
	uid := strconv.Itoa(os.Getuid())
	sudo := func(args ...string) error {
		out, err := exec.Command("sudo", append([]string{"-n"}, args...)...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("sudo %q: %w\n%s", args, err, out)
		}
		return nil
	}
	options := fmt.Sprintf("size=32m,uid=%s,gid=%d,mode=0700", uid, os.Getgid())
	if err := sudo("mount", "-t", "tmpfs", "-o", options, "qctrash", top); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		var last error
		if !testutil.Wait(deadline, func() bool { last = sudo("umount", top); return last == nil }) {
			t.Error(last)
		}
	})
	dir := filepath.Join(top, ".Trash-"+uid)
	if shared {
		all := filepath.Join(top, ".Trash")
		err := os.Mkdir(all, 0o700)
		if err == nil {
			err = os.Chmod(all, 0o777|os.ModeSticky)
		}
		if err != nil {
			t.Fatal(err)
		}
		dir = filepath.Join(all, uid)
	}
	return trashPlace{name, s.work(top), freedesktopBin(dir, top)}
}

// freedesktopBin reads the trash dir as its specification has it. top is the root of its file system, empty for the
// trash in the home folder.
func freedesktopBin(dir, top string) func(*testing.T, string) []string {
	return func(t *testing.T, origin string) (out []string) {
		t.Helper()
		infos, err := os.ReadDir(filepath.Join(dir, "info"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		for _, info := range infos {
			b, err := os.ReadFile(filepath.Join(dir, "info", info.Name()))
			if err != nil {
				t.Fatal(err)
			}
			_, rest, _ := strings.Cut(string(b), "\nPath=")
			line, _, _ := strings.Cut(rest, "\n")
			from, err := url.PathUnescape(line)
			if err != nil {
				t.Fatal(err)
			}
			if top != "" {
				from = filepath.Join(top, from) // it is written relative
			}
			if from == origin {
				out = append(out, filepath.Join(dir, "files", strings.TrimSuffix(info.Name(), ".trashinfo")))
			}
		}
		return out
	}
}

// recycleBinPlace is the Recycle Bin of the user on the volume of work. It removes only what came from work, and never
// empties the bin.
func recycleBinPlace(t *testing.T, work string) trashPlace {
	t.Helper()
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.VolumeName(work) + `\$Recycle.Bin\` + me.Uid // the SID on Windows
	each := func(t *testing.T, found func(info, data, origin string)) {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		for _, e := range entries {
			rest, ok := strings.CutPrefix(e.Name(), "$I")
			if !ok {
				continue
			}
			info := filepath.Join(dir, e.Name())
			if b, err := os.ReadFile(info); err == nil { // others may go meanwhile
				found(info, filepath.Join(dir, "$R"+rest), recycledOrigin(b))
			}
		}
	}
	t.Cleanup(func() {
		if !strings.HasPrefix(filepath.Base(work), trashFolder) {
			t.Fatalf("not a folder of the scenario: %q", work)
		}
		each(t, func(info, data, origin string) {
			if len(origin) <= len(work) || !strings.EqualFold(origin[:len(work)+1], work+`\`) {
				return
			}
			if err := errors.Join(os.RemoveAll(data), os.Remove(info)); err != nil {
				t.Error(err)
			}
		})
	})
	return trashPlace{"recycle bin", work, func(t *testing.T, want string) (out []string) {
		t.Helper()
		each(t, func(_, data, origin string) {
			if strings.EqualFold(origin, want) {
				out = append(out, data)
			}
		})
		return out
	}}
}

// recycledOrigin is the old path in the information of an entry of the Recycle Bin, "" if it makes no sense.
func recycledOrigin(b []byte) string {
	start := 24 // version, size and time
	if len(b) >= 28 && binary.LittleEndian.Uint64(b) == 2 {
		start = 28 // and the length of the path
	}
	var units []uint16
	for i := start; i+1 < len(b); i += 2 {
		unit := binary.LittleEndian.Uint16(b[i:])
		if unit == 0 {
			break
		}
		units = append(units, unit)
	}
	return string(utf16.Decode(units))
}

// space opens a space in the folder dir, so that the server knows its repository.
func (s *trashScenario) space(dir string) state.ID {
	s.t.Helper()
	self, err := os.Executable()
	if err != nil {
		s.t.Fatal(err)
	}
	tick := filepath.Join(s.m.root, "tick"+strconv.Itoa(s.spaces))
	s.spaces++
	var made api.Created
	s.c.must(api.MethodSpaceCreate, api.SpaceCreate{Launch: api.Launch{
		Dir: dir, Command: []string{self, "test-tick", tick}}}, &made)
	testutil.WaitFor(s.t, deadline, "the program in the space", func() bool {
		b, _ := os.ReadFile(tick)
		var pid, count int
		if n, _ := fmt.Sscan(string(b), &pid, &count); n != 2 {
			return false
		}
		s.m.seen = append(s.m.seen, process{pid, time.Now()})
		return true
	})
	return made.Space
}

// ends stops the server and checks that neither it nor a program in a space is left.
func (s *trashScenario) ends() {
	s.t.Helper()
	s.m.serverNow()
	s.c.must(api.MethodServerStop, nil, nil)
	s.c.stop() // a bridge that still has something to write would not end
	s.m.wantAllEnded()
}
