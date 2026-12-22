//go:build darwin

package pty

/*
#include <libproc.h>
*/
import "C"

import "unsafe"

// processDir returns the current directory of a process, "" if unknown.
func processDir(pid int) string {
	var info C.struct_proc_vnodepathinfo
	size := C.int(unsafe.Sizeof(info))
	if C.proc_pidinfo(C.int(pid), C.PROC_PIDVNODEPATHINFO, 0, unsafe.Pointer(&info), size) != size {
		return ""
	}
	return C.GoString(&info.pvi_cdir.vip_path[0])
}
