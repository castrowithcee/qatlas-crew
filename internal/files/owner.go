package files

import (
	"io/fs"
	"os"
	"os/user"
	"strconv"
	"strings"
	"sync"
)

// ownerNames holds the names of users by their ID, because the system may take a while to find one.
var ownerNames sync.Map

// foreignOwner names the user a file belongs to, or gives the ID of one without a name. It is empty for the user
// of this process and where files have no such owner.
func foreignOwner(info fs.FileInfo) string {
	uid, ok := ownerID(info)
	if !ok || int(uid) == os.Geteuid() {
		return ""
	}
	if name, ok := ownerNames.Load(uid); ok {
		return name.(string)
	}
	name := strconv.FormatUint(uint64(uid), 10)
	if u, err := user.LookupId(name); err == nil && u.Username != "" {
		name = strings.ToValidUTF8(u.Username, "\uFFFD")
	}
	ownerNames.Store(uid, name)
	return name
}
