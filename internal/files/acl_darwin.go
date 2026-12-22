package files

/*
#include <errno.h>
#include <fcntl.h>
#include <stddef.h>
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
*/
import "C"

import (
	"errors"
	"io/fs"
	"os"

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
