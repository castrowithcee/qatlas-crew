package files

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
	"golang.org/x/sys/windows"
)

// Reading and writing what Windows keeps about who may do what with an entry. The kit does so by path, which another
// program could lead elsewhere. Here all of it goes through handles that begin at the open folder.

func (t *Tree) security(rel string) (out fsys.Security, err error) {
	err = t.atEntry(rel, 0, func(h windows.Handle) (err error) {
		out, _, err = readSecurity(h)
		return err
	})
	return out, err
}

// setSecurity makes was to now, or fails with ErrSince if was is not what the entry has.
func (t *Tree) setSecurity(rel string, was, now fsys.Security) (err error) {
	now.Group, now.Folder, now.Link = was.Group, was.Folder, was.Link
	change := func(from, to fsys.Security) error { return t.changeSecurity(rel, from, to) }
	if was.Owner == now.Owner {
		return change(was, now)
	}
	withOwnerPrivileges(func() { err = ownerFirst(was, now, change) })
	return err
}

// ownerFirst changes all at once, or first the owner where only a new one may change the rest.
func ownerFirst(was, now fsys.Security, change func(from, to fsys.Security) error) error {
	owned := was
	owned.Owner = now.Owner
	err := change(was, now)
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) || winacl.Same(owned, now) || change(was, owned) != nil {
		return err
	}
	if err = change(owned, now); err != nil {
		if back := change(owned, was); back != nil {
			return errors.Join(err, fmt.Errorf("giving the owner back: %w", back))
		}
	}
	return err
}

// changeSecurity works on one handle, which has every right it needs before anything changes.
func (t *Tree) changeSecurity(rel string, was, now fsys.Security) error {
	var access uint32
	var what windows.SECURITY_INFORMATION
	if was.Owner != now.Owner {
		access |= windows.WRITE_OWNER
		what |= windows.OWNER_SECURITY_INFORMATION
	}
	if !winacl.SameList(was, now) || was.AutoInherited != now.AutoInherited {
		access |= windows.WRITE_DAC
		what |= windows.DACL_SECURITY_INFORMATION
	}
	attributes := was.Attributes != now.Attributes
	if attributes {
		access |= windows.FILE_WRITE_ATTRIBUTES
	}
	return t.atEntry(rel, access, func(h windows.Handle) error {
		present, bits, err := readSecurity(h)
		if err != nil {
			return err
		}
		if present.Folder != was.Folder || present.Link != was.Link || !winacl.Same(present, was) {
			return ErrSince
		}
		if attributes {
			if err := writeAttributes(h, withAttributes(bits, now.Attributes)); err != nil {
				return err
			}
		}
		if what == 0 {
			return nil
		}
		err = writeSecurity(h, what, was, now)
		if err != nil && attributes {
			_ = writeAttributes(h, bits)
		}
		return err
	})
}

// atEntry runs do with the entry rel itself, also a link, open with access and to be read. Each folder on the way is
// opened from the one before, and a link among them is ErrLink.
func (t *Tree) atEntry(rel string, access uint32, do func(windows.Handle) error) error {
	root, err := t.root.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	at := windows.Handle(root.Fd())
	if rel == "." {
		return do(at)
	}
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		last := i == len(parts)-1
		want := uint32(windows.FILE_READ_ATTRIBUTES)
		if last {
			want |= access | windows.READ_CONTROL
		}
		next, err := openIn(at, part, want)
		if err != nil {
			return err
		}
		defer func() { _ = windows.CloseHandle(next) }()
		if !last {
			if err := isWay(next); err != nil {
				return err
			}
		}
		at = next
	}
	return noOwner(do(at))
}

// openIn opens the entry name of the folder dir itself. CreateFile would always ask for the right to wait as well, which
// not even the owner has on an entry that is closed to all.
func openIn(dir windows.Handle, name string, access uint32) (h windows.Handle, err error) {
	object := windows.OBJECT_ATTRIBUTES{RootDirectory: dir, Attributes: windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE}
	object.Length = uint32(unsafe.Sizeof(object))
	if object.ObjectName, err = windows.NewNTUnicodeString(name); err != nil {
		return 0, err
	}
	const share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	var status windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&h, access, &object, &status, nil, 0, share, windows.FILE_OPEN, windows.FILE_OPEN_REPARSE_POINT, 0, 0)
	var nt windows.NTStatus
	switch {
	case errors.As(err, &nt) && nt == windows.STATUS_REPARSE_POINT_ENCOUNTERED:
		return 0, ErrLink
	case errors.As(err, &nt):
		return 0, nt.Errno()
	}
	return h, err
}

// isWay refuses what is no folder, and one that stands for another place.
func isWay(h windows.Handle) error {
	const surrogate = 0x20000000 // the bit of every tag of that kind
	bits, tag, err := lookUp(h)
	switch {
	case err != nil:
		return err
	case tag&surrogate != 0:
		return ErrLink
	case bits&windows.FILE_ATTRIBUTE_DIRECTORY == 0:
		return syscall.ENOTDIR
	}
	return nil
}

// noOwner is err, with the refusals of a new owner as a lack of rights.
func noOwner(err error) error {
	if errors.Is(err, windows.ERROR_INVALID_OWNER) || errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
		return windows.ERROR_ACCESS_DENIED
	}
	return err
}

// writeSecurity writes owner, list or both and makes sure that they are there. FAT takes them and forgets them, and a
// server may store something else.
func writeSecurity(h windows.Handle, what windows.SECURITY_INFORMATION, was, now fsys.Security) error {
	var flags uint32
	if err := windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, &flags, nil, 0); err == nil && flags&windows.FILE_PERSISTENT_ACLS == 0 {
		return ErrNoAccessList
	}
	set := func(s fsys.Security) error {
		raw, err := winacl.Descriptor(s)
		if err != nil {
			return err
		}
		// The type has pointers in it, so it needs their alignment and its whole size, also for a shorter one.
		const word, size = int(unsafe.Sizeof(uintptr(0))), int(unsafe.Sizeof(windows.SECURITY_DESCRIPTOR{}))
		whole := make([]uintptr, (len(raw)+size)/word+1)
		copy(unsafe.Slice((*byte)(unsafe.Pointer(&whole[0])), len(raw)), raw)
		return windows.SetKernelObjectSecurity(h, what, (*windows.SECURITY_DESCRIPTOR)(unsafe.Pointer(&whole[0])))
	}
	if err := set(now); err != nil {
		return err
	}
	got, _, err := readSecurity(h)
	if err == nil && got.Owner == now.Owner && winacl.SameList(got, now) {
		return nil
	}
	if err == nil {
		err = ErrOtherRights
	}
	return errors.Join(err, set(was))
}

var getKernelObjectSecurity = windows.NewLazySystemDLL("advapi32.dll").NewProc("GetKernelObjectSecurity")

// rawSecurity returns owner, group and list as they are stored. GetSecurityInfo may tidy them up.
func rawSecurity(h windows.Handle) ([]byte, error) {
	const what = windows.OWNER_SECURITY_INFORMATION | windows.GROUP_SECURITY_INFORMATION | windows.DACL_SECURITY_INFORMATION
	raw := make([]byte, 1024)
	for {
		var need uint32
		ok, _, err := getKernelObjectSecurity.Call(uintptr(h), what, uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)), uintptr(unsafe.Pointer(&need)))
		if ok != 0 {
			return raw, nil
		}
		if !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) || int(need) <= len(raw) {
			return nil, err
		}
		raw = make([]byte, need)
	}
}

// basicInfo is FILE_BASIC_INFO. A 0 leaves a value as it is.
type basicInfo struct {
	created, accessed, written, changed int64
	attributes                          uint32
	_                                   uint32
}

// lookUp returns all attributes of an entry as Windows numbers them, and what kind of link it is.
func lookUp(h windows.Handle) (bits, tag uint32, err error) {
	var basic basicInfo
	err = windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic)))
	if err != nil || basic.attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		return basic.attributes, 0, err
	}
	var kind struct{ attributes, tag uint32 }
	err = windows.GetFileInformationByHandleEx(h, windows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&kind)), uint32(unsafe.Sizeof(kind)))
	return basic.attributes, kind.tag, err
}

// readSecurity also returns all attributes of the entry.
func readSecurity(h windows.Handle) (fsys.Security, uint32, error) {
	bits, tag, err := lookUp(h)
	if err != nil {
		return fsys.Security{}, 0, err
	}
	raw, err := rawSecurity(h)
	if err != nil {
		return fsys.Security{}, 0, err
	}
	s, err := winacl.ParseDescriptor(raw)
	if err != nil {
		return fsys.Security{}, 0, err
	}
	s.Attributes = attributesFrom(bits)
	s.Folder = bits&windows.FILE_ATTRIBUTE_DIRECTORY != 0
	s.Link = tag == windows.IO_REPARSE_TAG_SYMLINK || tag == windows.IO_REPARSE_TAG_MOUNT_POINT
	return s, bits, nil
}

func writeAttributes(h windows.Handle, bits uint32) error {
	if bits == 0 {
		bits = windows.FILE_ATTRIBUTE_NORMAL
	}
	basic := basicInfo{attributes: bits}
	return windows.SetFileInformationByHandle(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic)))
}

var attributeBits = map[fsys.Attributes]uint32{fsys.ReadOnly: windows.FILE_ATTRIBUTE_READONLY,
	fsys.HiddenEntry: windows.FILE_ATTRIBUTE_HIDDEN, fsys.SystemEntry: windows.FILE_ATTRIBUTE_SYSTEM}

func attributesFrom(bits uint32) (out fsys.Attributes) {
	for a, bit := range attributeBits {
		if bits&bit != 0 {
			out |= a
		}
	}
	return out
}

// withAttributes keeps every other bit.
func withAttributes(bits uint32, want fsys.Attributes) uint32 {
	for a, bit := range attributeBits {
		if bits &^= bit; want&a != 0 {
			bits |= bit
		}
	}
	return bits
}

// withOwnerPrivileges runs do with what an administrator needs to take an entry and to give it to somebody else. Only
// the thread of do has the privileges, and it ends with it: elsewhere they would open what others keep to themselves.
// Who does not hold them goes without.
func withOwnerPrivileges(do func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread() // and never unlocked, so that the thread ends here
		enableOwnerPrivileges()
		do()
	}()
	<-done
}

func enableOwnerPrivileges() {
	if windows.ImpersonateSelf(windows.SecurityImpersonation) != nil {
		return
	}
	var token windows.Token
	if windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, false, &token) != nil {
		return
	}
	defer func() { _ = token.Close() }()
	for _, privilege := range []string{"SeTakeOwnershipPrivilege", "SeRestorePrivilege"} {
		name, err := windows.UTF16PtrFromString(privilege)
		if err != nil {
			continue
		}
		want := windows.Tokenprivileges{PrivilegeCount: 1}
		want.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
		if windows.LookupPrivilegeValue(nil, name, &want.Privileges[0].Luid) == nil {
			_ = windows.AdjustTokenPrivileges(token, false, &want, 0, nil, nil)
		}
	}
}
