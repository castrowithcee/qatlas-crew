package scenario

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	manager "github.com/castrowithcee/qatlas-crew/internal/client/machines"
)

// Files and Git work on a saved machine that is reached through a real ssh and sshd.
func TestRealSSH(t *testing.T) {
	bin, err := os.ReadFile(program(t))
	if err != nil {
		t.Fatal(err)
	}
	far, here := newMachine(t, bin), newMachine(t, bin)
	config := testSSHD(t, far)
	t.Cleanup(func() {
		if t.Failed() {
			for _, m := range []*machine{far, here} {
				log, _ := os.ReadFile(filepath.Join(m.root, "crew", "logs", "default.log"))
				t.Logf("log:\n%s", log)
			}
		}
		for _, m := range []*machine{here, far} {
			m.qcrew(0, "session", "stop")
		}
		endSharedSSH(here, config)
		far.noteSSH()
		for _, m := range []*machine{here, far} {
			m.wantAllEnded()
		}
	})
	here.startServer()
	here.qcrew(0, "machine", "add", "far", "--name", "far", "--ssh-config", config)
	far.serverNow()
	c := newSSHClient(t, here)

	c.choose(c.farID)
	for _, part := range []struct {
		name string
		run  func(*sshClient, *machine)
	}{
		{"copy and undo", sshCopy}, {"trash", sshTrash}, {"permissions", sshPermissions},
		{"archives", sshArchives}, {"disk usage", sshUsage}, {"clone, blame and compare", sshGit},
		{"compare folders", func(c *sshClient, far *machine) { sshCompare(c, here, far) }},
		{"switch and back", func(c *sshClient, far *machine) { sshSwitch(c, here, far) }},
	} {
		t.Run(part.name, func(t *testing.T) {
			if part.name == "trash" && runtime.GOOS == "windows" {
				t.Skip("the Recycle Bin is not part of this scenario")
			}
			outer := c.t
			c.t, far.t, here.t = t, t, t
			defer func() { c.t, far.t, here.t = outer, outer, outer }()
			c.choose(c.farID)
			part.run(c, far)
		})
	}
	far.serverNow()
}

// sshSwitch goes to this machine and back, and each time what is done lands on the machine that is shown.
func sshSwitch(c *sshClient, here, far *machine) {
	for i, step := range []struct {
		id string
		on *machine
	}{{manager.Own, here}, {c.farID, far}, {manager.Own, here}} {
		c.choose(step.id)
		name := fmt.Sprintf("switched%d", i)
		c.call(api.MethodFilesCreate, api.FilesCreate{FilesAt: api.FilesAt{Root: step.on.root, Path: name}}, nil)
		for _, m := range []*machine{here, far} {
			_, err := os.Stat(filepath.Join(m.root, name))
			if (err == nil) != (m == step.on) {
				c.t.Errorf("step %d: %s in %s: %v", i, name, m.root, err)
			}
		}
	}
}

var masterPID = regexp.MustCompile(`pid=(\d+)`)

// endSharedSSH ends the connections that ssh keeps open for later calls.
func endSharedSSH(here *machine, config string) {
	here.t.Helper()
	sockets, err := filepath.Glob(filepath.Join(here.root, "crew", "run", "cm-*"))
	if err != nil {
		here.t.Fatal(err)
	}
	for _, socket := range sockets {
		out := runTool(here.t, "ssh", "-F", config, "-S", socket, "-O", "check", "far")
		if found := masterPID.FindStringSubmatch(out); found != nil {
			pid, _ := strconv.Atoi(found[1])
			here.seen = append(here.seen, process{pid, time.Now()})
		}
		runTool(here.t, "ssh", "-F", config, "-S", socket, "-O", "exit", "far")
	}
}

// noteSSH notes the processes that sshd has run for the connections to m.
func (m *machine) noteSSH() {
	b, err := os.ReadFile(filepath.Join(m.root, "ssh", "pids"))
	if err != nil {
		m.t.Errorf("no command ran through sshd: %v", err)
	}
	for _, field := range strings.Fields(string(b)) {
		pid, err := strconv.Atoi(field)
		if err != nil {
			m.t.Fatal(err)
		}
		m.seen = append(m.seen, process{pid, time.Now()})
	}
}
