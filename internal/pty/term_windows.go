//go:build windows

package pty

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// PROC_THREAD_ATTRIBUTE_JOB_LIST is missing from x/sys/windows.
	procThreadAttributeJobList = 0x0002000D
	// treePoll is how often the descendants of a running program are recorded.
	treePoll = time.Second
)

var procUpdateProcThreadAttribute = kernel32.NewProc("UpdateProcThreadAttribute")

// winTerm is a program on a pseudoconsole. The program and everything it
// starts run in one job object, which is the session that Kill ends.
type winTerm struct {
	api     *conptyAPI
	inPipe  *os.File // write end of the console input
	outPipe *os.File // read end of the console output
	input   *inputQueue
	pid     uint32

	mu    sync.Mutex        // guards the fields below
	con   windows.Handle    // 0 once the console is being closed
	proc  windows.Handle    // 0 after Kill
	job   windows.Handle    // 0 after Kill
	known map[uint32]uint64 // descendants seen so far, pid → creation time

	started time.Time // no process table from before knows the program

	conOnce   sync.Once
	conClosed chan struct{} // closed when the console is gone

	stage    atomic.Int32  // signal of the Kill stage in progress, 0 before Kill
	ended    chan struct{} // closed when the program has been waited for
	res      Result
	waitErr  error
	killOnce sync.Once
	killErr  error
}

func startNative(opts Options) (Terminal, error) {
	api, err := conpty()
	if err != nil {
		return nil, err
	}
	// exec.LookPath skips directories that shadow a program on PATH.
	path, err := exec.LookPath(opts.Command[0])
	if err != nil {
		return nil, err
	}
	cmdline, err := windowsCommandLine(opts.Command)
	if err != nil {
		return nil, err
	}
	t, err := newConsole(api, opts.Size)
	if err != nil {
		return nil, err
	}
	env := envBlock(BuildEnv(os.Environ(), opts.Env, opts.Version))
	if err := t.spawn(path, cmdline, env, opts.Dir); err != nil {
		_ = t.outPipe.Close() // a console that cannot write does not block its close
		api.closeConsole(t.con)
		_ = t.inPipe.Close()
		return nil, err
	}
	t.input = newInputQueue(t.inPipe, InputQueueSize)
	go t.reap()
	return t, nil
}

// newConsole creates the pipes and the pseudoconsole between them.
func newConsole(api *conptyAPI, size Size) (*winTerm, error) {
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, os.NewSyscallError("CreatePipe", err)
	}
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		closeHandles(inR, inW)
		return nil, os.NewSyscallError("CreatePipe", err)
	}
	con, err := api.createConsole(size, inR, outW)
	closeHandles(inR, outW) // the console holds its own duplicates
	if err != nil {
		closeHandles(inW, outR)
		return nil, err
	}
	return &winTerm{
		api:       api,
		con:       con,
		inPipe:    os.NewFile(uintptr(inW), "conpty-in"),
		outPipe:   os.NewFile(uintptr(outR), "conpty-out"),
		conClosed: make(chan struct{}),
		ended:     make(chan struct{}),
	}, nil
}

func closeHandles(hs ...windows.Handle) {
	for _, h := range hs {
		_ = windows.CloseHandle(h)
	}
}

// spawn starts the program on the console. The job is attached through the
// attribute list, so the program is in the job before it runs.
func (t *winTerm) spawn(path, cmdline string, env []uint16, dir string) error {
	job, err := newJob()
	if err != nil {
		return err
	}
	attrs, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		closeHandles(job)
		return err
	}
	defer attrs.Delete()
	// The console attribute takes the handle itself as its value, which
	// ProcThreadAttributeListContainer.Update cannot express.
	r, _, e := syscall.SyscallN(procUpdateProcThreadAttribute.Addr(), uintptr(unsafe.Pointer(attrs.List())), 0,
		windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, uintptr(t.con), unsafe.Sizeof(t.con), 0, 0)
	if r == 0 {
		closeHandles(job)
		return os.NewSyscallError("UpdateProcThreadAttribute", e)
	}
	// Update keeps the pointer alive until Delete, as the API requires.
	jobs := []windows.Handle{job}
	if err := attrs.Update(procThreadAttributeJobList, unsafe.Pointer(&jobs[0]), unsafe.Sizeof(job)); err != nil {
		closeHandles(job)
		return os.NewSyscallError("UpdateProcThreadAttribute", err)
	}
	pi, err := createProcess(path, cmdline, env, dir, attrs.List())
	if err != nil {
		closeHandles(job)
		return err
	}
	closeHandles(pi.Thread)
	t.proc, t.pid, t.job = pi.Process, pi.ProcessId, job
	t.started = time.Now()
	t.known = map[uint32]uint64{pi.ProcessId: processCreated(pi.Process)}
	return nil
}

func createProcess(path, cmdline string, env []uint16, dir string, attrs *windows.ProcThreadAttributeList) (*windows.ProcessInformation, error) {
	app, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	line, err := windows.UTF16PtrFromString(cmdline)
	if err != nil {
		return nil, err
	}
	var cwd *uint16
	if dir != "" {
		if cwd, err = windows.UTF16PtrFromString(dir); err != nil {
			return nil, err
		}
	}
	si := &windows.StartupInfoEx{ProcThreadAttributeList: attrs}
	si.Cb = uint32(unsafe.Sizeof(*si))
	// Invalid standard handles keep the program from inheriting ours when
	// they are redirected; it gets the console's instead (as portable-pty).
	si.Flags = windows.STARTF_USESTDHANDLES
	si.StdInput, si.StdOutput, si.StdErr = windows.InvalidHandle, windows.InvalidHandle, windows.InvalidHandle
	pi := &windows.ProcessInformation{}
	err = windows.CreateProcess(app, line, nil, nil, false,
		windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT,
		&env[0], cwd, &si.StartupInfo, pi)
	if err != nil {
		return nil, &os.PathError{Op: "CreateProcess", Path: path, Err: err}
	}
	return pi, nil
}

// reap waits for the program, then closes the console so that Read reaches
// io.EOF once the output is drained.
func (t *winTerm) reap() {
	if err := t.watch(); err != nil {
		t.waitErr = os.NewSyscallError("WaitForSingleObject", err)
	} else if sig := t.stage.Load(); sig != 0 {
		t.res = Result{ExitCode: -1, Signal: int(sig)}
	} else {
		var code uint32
		if err := windows.GetExitCodeProcess(t.proc, &code); err != nil {
			t.waitErr = os.NewSyscallError("GetExitCodeProcess", err)
		}
		t.res = Result{ExitCode: int(code)}
	}
	t.input.Close()
	close(t.ended)
	t.closeConsole()
}

// watch waits for the program to end. Meanwhile, and once at the end, it
// records the program's descendants, so that Kill also finds grandchildren
// whose parent has ended and processes that left the job.
func (t *winTerm) watch() error {
	for {
		ev, err := windows.WaitForSingleObject(t.proc, uint32(treePoll/time.Millisecond))
		if err != nil {
			return err
		}
		running := ev == uint32(windows.WAIT_TIMEOUT)
		after := time.Now()
		if running {
			after = t.started // share the table, or many terminals cost much
		}
		t.mu.Lock()
		if table, read, err := sharedTable(after, treePoll); err == nil {
			t.track(table)
			created := windows.NsecToFiletime(read.UnixNano())
			forgetNewer(t.known, t.pid, uint64(created.HighDateTime)<<32|uint64(created.LowDateTime))
		}
		t.mu.Unlock()
		if !running {
			return nil
		}
	}
}

// closeConsole starts closing the console once. It runs in the background
// because closing can block until the output has been read.
func (t *winTerm) closeConsole() {
	t.conOnce.Do(func() {
		t.mu.Lock()
		con := t.con
		t.con = 0
		t.mu.Unlock()
		go func() {
			t.api.closeConsole(con)
			close(t.conClosed)
		}()
	})
}

func (t *winTerm) Read(p []byte) (int, error) {
	n, err := t.outPipe.Read(p)
	if errors.Is(err, os.ErrClosed) {
		err = io.EOF
	}
	return n, err
}

func (t *winTerm) Write(p []byte) (int, error) { return t.input.Write(p) }

func (t *winTerm) Resize(s Size) error {
	if _, err := coord(s); err != nil {
		return err
	}
	select {
	case <-t.ended:
		return ErrClosed
	default:
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.con == 0 {
		return ErrClosed
	}
	return t.api.resizeConsole(t.con, s)
}

func (t *winTerm) Wait() (Result, error) {
	<-t.ended
	return t.res, t.waitErr
}
