//go:build windows

package session

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The few COM calls behind Win32_Process.Create, for 64-bit Windows.

// Positions of methods in the tables of the interfaces, see wbemcli.h.
const (
	methodRelease       = 2  // IUnknown
	locatorConnect      = 3  // IWbemLocator
	servicesGetObject   = 6  // IWbemServices
	servicesExecMethod  = 24 // IWbemServices
	objectGet           = 4  // IWbemClassObject
	objectPut           = 5  // IWbemClassObject
	objectSpawnInstance = 15 // IWbemClassObject
	objectGetMethod     = 19 // IWbemClassObject
)

const (
	clsctxInprocServer  = 1
	authnWinNT          = 10
	authnLevelCall      = 3
	impLevelImpersonate = 3
	variantI4           = 3
	variantBSTR         = 8
	variantUnknown      = 13

	comAlreadyInitialized = syscall.Errno(1)          // S_FALSE
	comOtherModel         = syscall.Errno(0x80010106) // RPC_E_CHANGED_MODE
)

var (
	ole32                 = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInstance  = ole32.NewProc("CoCreateInstance")
	procCoSetProxyBlanket = ole32.NewProc("CoSetProxyBlanket")
	oleaut32              = windows.NewLazySystemDLL("oleaut32.dll")
	procSysAllocString    = oleaut32.NewProc("SysAllocString")
	procSysFreeString     = oleaut32.NewProc("SysFreeString")

	clsidWbemLocator = windows.GUID{Data1: 0x4590f811, Data2: 0x1d3a, Data3: 0x11d0, Data4: [8]byte{0x89, 0x1f, 0, 0xaa, 0, 0x4b, 0x2e, 0x24}}
	iidIWbemLocator  = windows.GUID{Data1: 0xdc12a687, Data2: 0x737f, Data3: 0x11cf, Data4: [8]byte{0x88, 0x4d, 0, 0xaa, 0, 0x4b, 0x2e, 0x24}}
)

// comObject is a pointer to any COM interface.
type comObject struct{ methods *[64]uintptr }

// call runs a method. Pointers must be converted to uintptr in the argument
// list, so that they stay valid.
//
//go:uintptrescapes
func (o *comObject) call(what string, method int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.methods[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return comError(what, r)
}

func (o *comObject) release() {
	if o != nil {
		_, _, _ = syscall.SyscallN(o.methods[methodRelease], uintptr(unsafe.Pointer(o)))
	}
}

func comError(what string, r uintptr) error {
	if int32(r) >= 0 {
		return nil
	}
	return fmt.Errorf("WMI: %s failed with 0x%08x", what, uint32(r))
}

// variant is a VARIANT, whose value is as long as two pointers.
type variant struct {
	kind  uint16
	_     [3]uint16
	value uintptr
	_     uintptr
}

func number(v uint32) variant { return variant{kind: variantI4, value: uintptr(v)} }

// strings16 makes strings for COM and frees them together.
type strings16 []uintptr

func (l *strings16) add(s string) (uintptr, error) {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return 0, err
	}
	b, _, _ := procSysAllocString.Call(uintptr(unsafe.Pointer(p)))
	if b == 0 {
		return 0, errors.New("WMI: out of memory")
	}
	*l = append(*l, b)
	return b, nil
}

func (l strings16) free() {
	for _, b := range l {
		_, _, _ = procSysFreeString.Call(b)
	}
}

// createProcessWMI has the WMI service start a process without a console and
// returns its id. The process runs as this user but does not descend from this
// process.
func createProcessWMI(commandLine, dir string) (uint32, error) {
	type result struct {
		pid uint32
		err error
	}
	done := make(chan result, 1)
	go func() {
		runtime.LockOSThread() // COM belongs to the thread
		defer runtime.UnlockOSThread()
		err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
		if err != nil && err != comAlreadyInitialized && err != comOtherModel {
			done <- result{err: fmt.Errorf("WMI: CoInitializeEx: %w", err)}
			return
		}
		if err != comOtherModel {
			defer windows.CoUninitialize()
		}
		pid, err := createProcess(commandLine, dir)
		done <- result{pid, err}
	}()
	select {
	case r := <-done:
		return r.pid, r.err
	case <-time.After(startTimeout):
		return 0, errors.New("WMI does not answer")
	}
}

// createProcess runs on a thread with COM.
func createProcess(commandLine, dir string) (uint32, error) {
	var texts strings16
	defer texts.free()
	services, err := connectWMI(&texts)
	if err != nil {
		return 0, err
	}
	defer services.release()

	startup, err := newStartup(services, &texts)
	if err != nil {
		return 0, err
	}
	defer startup.release()
	process, err := getClass(services, "Win32_Process", &texts)
	if err != nil {
		return 0, err
	}
	defer process.release()
	in, err := newCreateCall(process)
	if err != nil {
		return 0, err
	}
	defer in.release()

	line, err := texts.add(commandLine)
	if err != nil {
		return 0, err
	}
	cwd, err := texts.add(dir)
	if err != nil {
		return 0, err
	}
	err = errors.Join(
		in.put("CommandLine", variant{kind: variantBSTR, value: line}),
		in.put("CurrentDirectory", variant{kind: variantBSTR, value: cwd}),
		in.put("ProcessStartupInformation", variant{kind: variantUnknown, value: uintptr(unsafe.Pointer(startup))}),
	)
	if err != nil {
		return 0, err
	}
	return runCreate(services, in, &texts)
}

func connectWMI(texts *strings16) (*comObject, error) {
	var locator, services *comObject
	r, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidWbemLocator)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIWbemLocator)), uintptr(unsafe.Pointer(&locator)))
	if err := comError("CoCreateInstance", r); err != nil {
		return nil, err
	}
	defer locator.release()
	namespace, err := texts.add(`ROOT\CIMV2`)
	if err != nil {
		return nil, err
	}
	if err := locator.call("ConnectServer", locatorConnect, namespace, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&services))); err != nil {
		return nil, err
	}
	// WMI starts the process as the caller only if it may impersonate it.
	r, _, _ = procCoSetProxyBlanket.Call(uintptr(unsafe.Pointer(services)), authnWinNT, 0, 0,
		authnLevelCall, impLevelImpersonate, 0, 0)
	if err := comError("CoSetProxyBlanket", r); err != nil {
		services.release()
		return nil, err
	}
	return services, nil
}

func getClass(services *comObject, name string, texts *strings16) (*comObject, error) {
	path, err := texts.add(name)
	if err != nil {
		return nil, err
	}
	var class *comObject
	err = services.call("GetObject "+name, servicesGetObject, path, 0, 0, uintptr(unsafe.Pointer(&class)), 0)
	return class, err
}

// newStartup describes a process without a console.
func newStartup(services *comObject, texts *strings16) (*comObject, error) {
	class, err := getClass(services, "Win32_ProcessStartup", texts)
	if err != nil {
		return nil, err
	}
	defer class.release()
	startup, err := class.spawn()
	if err != nil {
		return nil, err
	}
	if err := startup.put("CreateFlags", number(windows.DETACHED_PROCESS)); err != nil {
		startup.release()
		return nil, err
	}
	return startup, nil
}

// newCreateCall returns an object for the arguments of Win32_Process.Create.
func newCreateCall(process *comObject) (*comObject, error) {
	name, err := windows.UTF16PtrFromString("Create")
	if err != nil {
		return nil, err
	}
	var signature *comObject
	if err := process.call("GetMethod", objectGetMethod, uintptr(unsafe.Pointer(name)), 0,
		uintptr(unsafe.Pointer(&signature)), 0); err != nil {
		return nil, err
	}
	defer signature.release()
	return signature.spawn()
}

func (o *comObject) spawn() (*comObject, error) {
	var instance *comObject
	err := o.call("SpawnInstance", objectSpawnInstance, 0, uintptr(unsafe.Pointer(&instance)))
	return instance, err
}

// put sets a property. The object keeps a copy of the value.
func (o *comObject) put(name string, v variant) error {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	return o.call("Put "+name, objectPut, uintptr(unsafe.Pointer(n)), 0, uintptr(unsafe.Pointer(&v)), 0)
}

// number reads a numeric property.
func (o *comObject) number(name string) (uint32, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	var v variant
	if err := o.call("Get "+name, objectGet, uintptr(unsafe.Pointer(n)), 0, uintptr(unsafe.Pointer(&v)), 0, 0); err != nil {
		return 0, err
	}
	if v.kind != variantI4 {
		return 0, fmt.Errorf("WMI: %s has type %d", name, v.kind)
	}
	return uint32(v.value), nil
}

func runCreate(services, in *comObject, texts *strings16) (uint32, error) {
	class, err := texts.add("Win32_Process")
	if err != nil {
		return 0, err
	}
	method, err := texts.add("Create")
	if err != nil {
		return 0, err
	}
	var out *comObject
	if err := services.call("ExecMethod", servicesExecMethod, class, method, 0, 0, uintptr(unsafe.Pointer(in)),
		uintptr(unsafe.Pointer(&out)), 0); err != nil {
		return 0, err
	}
	defer out.release()
	code, err := out.number("ReturnValue")
	if err != nil {
		return 0, err
	}
	if code != 0 {
		return 0, fmt.Errorf("WMI: Win32_Process.Create returned %d", code)
	}
	return out.number("ProcessId")
}
