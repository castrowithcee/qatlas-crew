//go:build windows

package pty

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-crew/internal/pty/conptyfiles"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

var scripts = testScripts{
	readLine: `$x = Read-Host; "got:$x"`,
	exit7:    `exit 7`,
	size:     `$s = { '{0}x{1}' -f [Console]::WindowHeight, [Console]::WindowWidth }; & $s; $null = Read-Host; & $s`,
	env: `function v($n) { $x = [Environment]::GetEnvironmentVariable($n); if ($null -eq $x) { 'unset' } else { $x } }; ` +
		`'[' + ((v TMUX), (v CLAUDECODE), (v CLAUDE_CODE_SESSION_ID), (v TERM), (v QCREW), (v QCREW_PANE_ID) -join '][') + ']'`,
	tick: `while ($true) { 'tick'; Start-Sleep -Milliseconds 100 }`,
}

// start runs a PowerShell script in a terminal.
func start(t *testing.T, script string, extra ...string) (Terminal, *output, *[]int) {
	t.Helper()
	return startCommand(t, []string{DefaultCommand()[0], "-NoLogo", "-NoProfile", "-Command", script}, extra...)
}

// startCommand runs a program with a private profile directory and without
// PowerShell's update check, which would use the network. At the end of the
// test it kills the terminal and proves that no process of the job, and none
// of the tracked pids, is left.
func startCommand(t *testing.T, command []string, extra ...string) (Terminal, *output, *[]int) {
	t.Helper()
	home := t.TempDir()
	env := []string{
		"USERPROFILE=" + home, "HOME=" + home,
		"APPDATA=" + filepath.Join(home, "Roaming"), "LOCALAPPDATA=" + filepath.Join(home, "Local"),
		"PSModuleAnalysisCachePath=" + filepath.Join(home, "ModuleAnalysisCache"),
		"POWERSHELL_UPDATECHECK=Off", "POWERSHELL_TELEMETRY_OPTOUT=1",
	}
	term, err := Start(Options{Command: command, Dir: home, Env: append(env, extra...)})
	return track(t, term, err)
}

func track(t *testing.T, term Terminal, err error) (Terminal, *output, *[]int) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	wt := term.(*winTerm)
	out := readAll(term)
	pids := &[]int{int(wt.pid)}
	t.Cleanup(func() {
		wt.mu.Lock()
		inJob, _, _ := wt.jobPIDs() // both empty once Kill has run
		var inTree []uint32
		if table, err := recentTable(time.Now()); err == nil {
			inTree = wt.track(table)
		}
		wt.mu.Unlock()
		for _, pid := range append(inJob, inTree...) {
			*pids = append(*pids, int(pid))
		}
		created := createdAt(*pids)
		if err := term.Kill(); err != nil {
			t.Errorf("Kill: %v", err)
		}
		for _, pid := range *pids {
			if alive(pid, created[pid]) {
				t.Errorf("process %d is left", pid)
			}
		}
	})
	return term, out, pids
}

// createdAt records the creation times of processes, so that a pid reused
// after their end is not taken for them.
func createdAt(pids []int) map[int]uint64 {
	out := map[int]uint64{}
	for _, pid := range pids {
		out[pid] = creationTime(uint32(pid))
	}
	return out
}

// alive reports whether pid names the process created at created and it
// has not exited.
func alive(pid int, created uint64) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	ev, err := windows.WaitForSingleObject(h, 0)
	return err == nil && ev != windows.WAIT_OBJECT_0 && processCreated(h) == created
}

// cmd.exe takes input, follows a resize and gets the text after /c as
// written: quoting it would break the quotes of for /f and of echo.
func TestCmdExe(t *testing.T) {
	rows := `(for /f "tokens=2" %a in ('mode con ^| findstr Lines') do @echo rows=%a)`
	term, out, _ := startCommand(t, []string{"cmd.exe", "/v:on", "/d", "/c",
		rows + `&set /p x=&` + rows + `&echo got:!x!&echo "hi"`})
	waitOutput(t, out, "rows=24")
	if err := term.Resize(Size{Cols: 100, Rows: 30}); err != nil {
		t.Fatal(err)
	}
	term.Write([]byte("in\r"))
	waitOutput(t, out, "rows=30")
	waitOutput(t, out, "got:in")
	waitOutput(t, out, `"hi"`)
	if res, err := term.Wait(); err != nil || res != (Result{}) {
		t.Fatalf("Wait = %+v, %v", res, err)
	}
}

// A directory on PATH named like the program does not shadow it (herdr:
// skip directories when resolving Windows programs).
func TestStartSkipsDirectoriesOnPath(t *testing.T) {
	root := t.TempDir()
	shadow, found := filepath.Join(root, "shadow"), filepath.Join(root, "real")
	for _, d := range []string{filepath.Join(shadow, "qcrewprobe"), filepath.Join(shadow, "qcrewprobe.EXE"), found} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	probe, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "where.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(found, "qcrewprobe.exe"), probe, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shadow+string(os.PathListSeparator)+found)
	t.Setenv("PATHEXT", ".EXE")
	term, _, _ := startCommand(t, []string{"qcrewprobe", "/?"})
	if _, err := term.Wait(); err != nil {
		t.Fatal(err)
	}
}

// With Win32 input mode the console tells Shift+Enter from Enter.
func TestShiftEnter(t *testing.T) {
	term, out, _ := start(t, `'ready'; $a = [Console]::ReadKey($true); $b = [Console]::ReadKey($true); `+
		`'keys:{0}+{1}/{2}+{3}' -f $a.Key, [int]$a.Modifiers, $b.Key, [int]$b.Modifiers`)
	waitOutput(t, out, "ready")
	// Enter, then Shift+Enter down and up as Win32 input records:
	// ESC [ Vk ; Sc ; Uc ; Kd ; Cs ; Rc _ with SHIFT_PRESSED (0x10).
	term.Write([]byte("\r\x1b[13;28;13;1;16;1_\x1b[13;28;13;0;16;1_"))
	waitOutput(t, out, "keys:Enter+0/Enter+2") // ConsoleModifiers.Shift is 2
}

var stageSignals = []int{int(syscall.SIGHUP), int(syscall.SIGTERM), int(syscall.SIGKILL)}

// Kill ends the program, a child on the console and a child without one,
// which only the job reaches.
func TestKillEndsEveryProcessOfTheJob(t *testing.T) {
	term, out, pids := start(t, `$exe = (Get-Process -Id $PID).Path; foreach ($hidden in $false, $true) { `+
		`$i = [Diagnostics.ProcessStartInfo]@{ FileName = $exe; Arguments = '-NoProfile -Command Start-Sleep 300'; UseShellExecute = $false; CreateNoWindow = $hidden }; `+
		`'child=' + [Diagnostics.Process]::Start($i).Id }; Start-Sleep 300`)
	testutil.WaitFor(t, wait, "two children", func() bool { return len(childPIDs(out)) == 2 })
	*pids = append(*pids, childPIDs(out)...)
	before := describe(term.(*winTerm), childPIDs(out))
	created := createdAt(*pids)
	begin := time.Now()
	if err := term.Kill(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(begin); d > 5*time.Second {
		t.Fatalf("Kill took %s", d)
	}
	res, _ := term.Wait()
	if res.ExitCode != -1 || !slices.Contains(stageSignals, res.Signal) {
		t.Fatalf("Wait = %+v", res)
	}
	testutil.WaitFor(t, wait, "EOF after Kill", out.ended)
	if _, err := term.Write([]byte("x")); !errors.Is(err, ErrClosed) {
		t.Fatalf("Write after Kill: %v", err)
	}
	for _, pid := range *pids {
		if alive(pid, created[pid]) {
			t.Errorf("process %d is left; before Kill: %s; now: %s", pid, before[pid], describe(nil, []int{pid})[pid])
		}
	}
}

// A program whose parent has ended is still found and ended with the terminal.
func TestKillEndsAProgramWithoutItsParent(t *testing.T) {
	term, out, pids := startCommand(t, []string{"cmd.exe", "/d", "/c", `start "" /b cmd.exe /d /c start "" /b ` +
		`powershell.exe -NoLogo -NoProfile -Command "'child=' + $PID; Start-Sleep 300" & set /p x=`})
	testutil.WaitFor(t, wait, "the program", func() bool { return len(childPIDs(out)) > 0 })
	*pids = append(*pids, childPIDs(out)...)
	testutil.WaitFor(t, wait, "the end of its parent", func() bool {
		table, err := processTable()
		if err != nil {
			return false
		}
		child, ok := table[uint32((*pids)[1])]
		_, parent := table[child.parent]
		return ok && !parent
	})
	created := createdAt(*pids)
	if err := term.Kill(); err != nil {
		t.Fatal(err)
	}
	for _, pid := range *pids {
		if alive(pid, created[pid]) {
			t.Errorf("process %d is left", pid)
		}
	}
}

// Terminals that wake at different times share the process table all the same.
func TestTerminalsShareTheProcessTable(t *testing.T) {
	const terminals, looks = 8, 4
	for range terminals {
		_, out, _ := startCommand(t, []string{"cmd.exe", "/d", "/c", "echo ready& set /p x="})
		waitOutput(t, out, "ready")
		<-time.After(treePoll / terminals) // spreads the times at which they wake
	}
	begin := time.Now()
	var reads []time.Time
	testutil.WaitFor(t, wait, "the terminals to look", func() bool {
		lastTable.mu.Lock()
		at := lastTable.at
		lastTable.mu.Unlock()
		if at.After(begin) && (len(reads) == 0 || at.After(reads[len(reads)-1])) {
			reads = append(reads, at)
		}
		return len(reads) == looks
	})
	for i, at := range reads[1:] {
		if since := at.Sub(reads[i]); since < treePoll {
			t.Errorf("the table was read again after %s", since)
		}
	}
}

var procIsProcessInJob = kernel32.NewProc("IsProcessInJob")

// describe reports name, creation time and job membership of processes, for
// a failure message: in the terminal's job if term is given, else in any.
func describe(term *winTerm, pids []int) map[int]string {
	table, _ := processTable()
	out := map[int]string{}
	for _, pid := range pids {
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
		if err != nil {
			out[pid] = err.Error()
			continue
		}
		var job windows.Handle
		which := "any job"
		if term != nil {
			term.mu.Lock()
			job, which = term.job, "our job"
		}
		var in int32
		r, _, e := syscall.SyscallN(procIsProcessInJob.Addr(), uintptr(h), uintptr(job), uintptr(unsafe.Pointer(&in)))
		if term != nil {
			term.mu.Unlock()
		}
		member := fmt.Sprintf("in %s: %v", which, in != 0)
		if r == 0 {
			member = fmt.Sprintf("in %s: %v", which, e)
		}
		out[pid] = fmt.Sprintf("%s, created %d, %s", table[uint32(pid)].name, processCreated(h), member)
		windows.CloseHandle(h)
	}
	return out
}

func TestForeground(t *testing.T) {
	term, out, _ := start(t, `'ready'; & (Get-Process -Id $PID).Path -NoProfile -Command 'Start-Sleep 301'`)
	waitOutput(t, out, "ready")
	shell := windowsName(DefaultCommand()[0])
	testutil.WaitFor(t, wait, "the child shell in the foreground", func() bool {
		p, err := term.Foreground()
		return err == nil && strings.EqualFold(p.Name, shell) && len(p.Args) > 0 && p.Args[len(p.Args)-1] == "Start-Sleep 301" && !p.Own
	})
	if job, err := term.ForegroundJob(); err != nil || len(job) == 0 || !strings.EqualFold(job[0].Name, shell) {
		t.Fatalf("ForegroundJob = %+v, %v", job, err)
	}
	term.Kill()
	if _, err := term.Foreground(); !errors.Is(err, ErrNoForeground) {
		t.Fatalf("Foreground after Kill: %v", err)
	}
}

func TestPlace(t *testing.T) {
	term, out, _ := start(t, `$p = (Get-Process -Id $PID).Path; `+
		`$null = Start-Process -NoNewWindow -PassThru $p '-NoProfile -Command Start-Sleep 302'; 'ready'; `+
		`$null = Read-Host; & $p -NoProfile -Command 'Start-Sleep 301'`)
	waitOutput(t, out, "ready")
	front := func(last string) (p Process) {
		t.Helper()
		testutil.WaitFor(t, wait, last+" in the foreground", func() bool {
			var err error
			p, err = term.Foreground()
			return err == nil && strings.HasSuffix(strings.Join(p.Args, " "), last)
		})
		return p
	}
	place := func(id ProcessID, want Place) {
		t.Helper()
		if got, err := term.Place(id); got != want || err != nil {
			t.Errorf("Place(%+v) = %q, %v, want %q", id, got, err, want)
		}
	}
	first := front("Start-Sleep 302").ID
	place(first, Front)
	place(ProcessID{PID: first.PID, Start: first.Start + 1}, Gone)
	term.Write([]byte("\r"))
	place(front("Start-Sleep 301").ID, Front)
	place(first, Behind)
	term.Kill()
	if _, err := term.Place(first); !errors.Is(err, ErrNoForeground) {
		t.Errorf("Place after Kill: %v", err)
	}
}

func TestForegroundIsTheProgramWithoutChildren(t *testing.T) {
	term, out, _ := start(t, `'ready'; Start-Sleep 300`)
	waitOutput(t, out, "ready")
	p, err := term.Foreground()
	if err != nil || !strings.EqualFold(p.Name, windowsName(DefaultCommand()[0])) ||
		len(p.Args) == 0 || p.Args[len(p.Args)-1] != `'ready'; Start-Sleep 300` {
		t.Fatalf("Foreground = %+v, %v", p, err)
	}
}

func TestSystemConptyLoads(t *testing.T) {
	api, err := conpty() // TestMain rules out the embedded runtime
	if err != nil || api.create == 0 || api.resize == 0 || api.close == 0 || api.dir != "" {
		t.Fatalf("conpty = %+v, %v", api, err)
	}
	if _, err := newConptyAPI(func(string) (uintptr, error) { return 0, errors.New("missing") }); err == nil {
		t.Fatal("a runtime without entry points loaded")
	}
	if _, err := coord(Size{Cols: 1 << 15, Rows: 1}); err == nil {
		t.Fatal("width beyond COORD accepted")
	}
}

// conptyChildEnv marks the test process that may load the embedded runtime.
const conptyChildEnv = "QCREW_TEST_CONPTY_CHILD"

// Only the child of TestEmbeddedConptyRuns uses the embedded runtime, so that
// no other test writes into the real home. A relative directory is rejected,
// which leaves the system's runtime.
func TestMain(m *testing.M) {
	if os.Getenv(conptyChildEnv) == "" {
		os.Setenv(conptyDirEnv, "none")
	}
	os.Exit(m.Run())
}

// The embedded runtime is written below the home and used, not the system's:
// the console host of the program is the OpenConsole.exe from there. It runs
// in a process of its own because a loaded DLL cannot be removed.
func TestEmbeddedConptyRuns(t *testing.T) {
	if os.Getenv(conptyChildEnv) != "" {
		runEmbeddedConpty(t)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestEmbeddedConptyRuns$", "-test.timeout=2m", "-test.v")
	cmd.Env = append(os.Environ(), conptyChildEnv+"=1", conptyDirEnv+"=", store.EnvHome+"="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: TestEmbeddedConptyRuns") {
		t.Fatalf("child: %v\n%s", err, out)
	}
}

func runEmbeddedConpty(t *testing.T) {
	home, err := store.Home()
	if err != nil {
		t.Fatal(err)
	}
	dir := conptyfiles.CacheDir(home.Cache(), conptyfiles.Runtime[runtime.GOARCH])
	if api, err := conpty(); err != nil || api.dir != dir {
		t.Fatalf("conpty = %+v, %v", api, err)
	}
	// Runs after the cleanup of start: the hosts must be gone as well.
	t.Cleanup(func() {
		testutil.WaitFor(t, wait, "the console host to end", func() bool { return len(consoleHosts(t)) == 0 })
	})
	_, out, _ := start(t, `'ready'; Start-Sleep 300`)
	waitOutput(t, out, "ready")
	hosts := consoleHosts(t)
	if !slices.ContainsFunc(hosts, func(p string) bool {
		return strings.HasPrefix(strings.ToLower(p), strings.ToLower(dir+string(filepath.Separator)))
	}) {
		t.Fatalf("no console host from %s among %v", dir, hosts)
	}
}

// consoleHosts returns the image paths of the OpenConsole.exe processes that
// this process started.
func consoleHosts(t *testing.T) []string {
	t.Helper()
	table, err := processTable()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for pid, e := range table {
		if e.parent != uint32(os.Getpid()) || !strings.EqualFold(e.name, "OpenConsole.exe") {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			continue
		}
		buf := make([]uint16, windows.MAX_LONG_PATH)
		n := uint32(len(buf))
		if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
			out = append(out, windows.UTF16ToString(buf[:n]))
		}
		windows.CloseHandle(h)
	}
	return out
}

// A runtime that fails its checksum, a relative directory or a missing one
// leaves the system's runtime in charge, and programs still start.
func TestBundledConptyFallsBackToSystem(t *testing.T) {
	dir := t.TempDir()
	for _, f := range conptyfiles.Runtime[runtime.GOARCH] {
		p := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("not the runtime"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{dir, "conpty", filepath.Join(dir, "missing")} {
		t.Setenv(conptyDirEnv, d)
		if api, err := conpty(); err != nil || api.dir != "" {
			t.Fatalf("%s: conpty = %+v, %v", d, api, err)
		}
	}
	// A home the embedded runtime cannot be written to.
	t.Setenv(conptyDirEnv, "")
	t.Setenv(store.EnvHome, "relative")
	if api, err := conpty(); err != nil || api.dir != "" {
		t.Fatalf("unusable home: conpty = %+v, %v", api, err)
	}
	_, out, _ := start(t, `'ready'`)
	waitOutput(t, out, "ready")
}
