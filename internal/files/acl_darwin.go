package files

/*
#include <errno.h>
#include <fcntl.h>
#include <stddef.h>
#include <stdlib.h>
#include <sys/acl.h>
#include <sys/stat.h>
#include <unistd.h>

// remove_acl takes the access list from fd. Setting an empty one would leave the file with an empty list.
static int remove_acl(int fd) {
	filesec_t sec = filesec_init();
	if (sec == NULL) return -1;
	int res = filesec_set_property(sec, FILESEC_ACL, _FILESEC_REMOVE_ACL);
	if (res == 0) res = fchmodx_np(fd, sec);
	filesec_free(sec);
	return res;
}

// copy_acl gives fd the access list of from, or none. fcopyfile would mix in what fd inherited from its folder and
// leave out what from inherited.
static int copy_acl(int fd, int from) {
	acl_t acl = acl_get_fd_np(from, ACL_TYPE_EXTENDED);
	if (acl != NULL) {
		int res = acl_set_fd_np(fd, acl, ACL_TYPE_EXTENDED);
		acl_free(acl);
		return res;
	}
	if (errno != ENOENT) return -1;
	acl = acl_get_fd_np(fd, ACL_TYPE_EXTENDED);
	if (acl == NULL) return errno == ENOENT ? 0 : -1;
	acl_free(acl);
	return remove_acl(fd);
}

// has_acl reports whether path has an access list, with inherited one that its new entries get. It is -1 if
// that is not known.
static int has_acl(const char *path, int inherited) {
	acl_t acl = acl_get_link_np(path, ACL_TYPE_EXTENDED);
	if (acl == NULL) return errno == ENOENT ? 0 : -1;
	int found = !inherited;
	acl_entry_t entry;
	acl_flagset_t flags;
	int id = ACL_FIRST_ENTRY;
	while (!found && acl_get_entry(acl, id, &entry) == 0) {
		found = acl_get_flagset_np(entry, &flags) != 0 || acl_get_flag_np(flags, ACL_ENTRY_FILE_INHERIT) != 0 ||
			acl_get_flag_np(flags, ACL_ENTRY_DIRECTORY_INHERIT) != 0;
		id = ACL_NEXT_ENTRY;
	}
	acl_free(acl);
	return found;
}
*/
import "C"

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"unsafe"

	"golang.org/x/sys/unix"
)

// keepAccessList gives f the access list of from.
func keepAccessList(f, from *os.File) error {
	if C.copy_acl(C.int(f.Fd()), C.int(from.Fd())) != 0 {
		return ErrRights
	}
	// A list that forbids to delete the file also forbids to rename it or to clean it up.
	if errors.Is(unix.Access(f.Name(), C._DELETE_OK), fs.ErrPermission) {
		_ = C.remove_acl(C.int(f.Fd()))
		return ErrRights
	}
	return nil
}

// plainRights refuses a file with an access list, and one whose folder gives new files one.
func plainRights(name string) error {
	file, folder := C.CString(name), C.CString(path.Dir(name)+"/.")
	defer C.free(unsafe.Pointer(file))
	defer C.free(unsafe.Pointer(folder))
	if C.has_acl(file, 0) != 0 || C.has_acl(folder, 1) != 0 {
		return ErrRights
	}
	return nil
}
