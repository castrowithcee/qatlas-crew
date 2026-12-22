//go:build windows

package pty

import (
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Dir returns the current directory of the started program as the system knows
// it. PowerShell does not change it on its own, see promptReport.
func (t *winTerm) Dir() string {
	select {
	case <-t.ended:
		return ""
	default:
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, t.pid)
	if err != nil {
		return ""
	}
	defer closeHandles(h)
	// shortcut: a 32-bit program keeps its directory in a second block that
	// is not read, upgrade when 32-bit shells matter.
	var wow bool
	if windows.IsWow64Process(h, &wow) != nil || wow {
		return ""
	}
	var basic windows.PROCESS_BASIC_INFORMATION
	var n uint32
	if windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation,
		unsafe.Pointer(&basic), uint32(unsafe.Sizeof(basic)), &n) != nil {
		return ""
	}
	var peb windows.PEB
	var params windows.RTL_USER_PROCESS_PARAMETERS
	if !readMemory(h, uintptr(unsafe.Pointer(basic.PebBaseAddress)), unsafe.Pointer(&peb), unsafe.Sizeof(peb)) ||
		!readMemory(h, uintptr(unsafe.Pointer(peb.ProcessParameters)), unsafe.Pointer(&params), unsafe.Sizeof(params)) {
		return ""
	}
	name := params.CurrentDirectory.DosPath
	text := make([]uint16, name.Length/2)
	if len(text) == 0 ||
		!readMemory(h, uintptr(unsafe.Pointer(name.Buffer)), unsafe.Pointer(&text[0]), uintptr(len(text))*2) {
		return ""
	}
	return filepath.Clean(windows.UTF16ToString(text)) // drops the final backslash
}

// readMemory fills size bytes at to from the address at in another process.
func readMemory(process windows.Handle, at uintptr, to unsafe.Pointer, size uintptr) bool {
	return windows.ReadProcessMemory(process, at, (*byte)(to), size, nil) == nil
}
