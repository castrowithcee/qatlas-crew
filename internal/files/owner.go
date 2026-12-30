package files

import (
	"io/fs"
	"os"
	"os/user"
	"strconv"
	"strings"
	"sync"
)

// ownerNames and groupNames hold names by their ID, because the system may take a while to find one.
var ownerNames, groupNames sync.Map

// foreignOwner names the user a file belongs to, or gives the ID of one without a name. It is empty for the user
// of this process and where files have no such owner.
func foreignOwner(info fs.FileInfo) string {
	uid, ok := ownerID(info)
	if !ok || int(uid) == os.Geteuid() {
		return ""
	}
	return userName(int(uid))
}

// userName is the name of the user with that ID, or the ID of one without a name.
func userName(id int) string {
	return accountName(&ownerNames, id, func(id string) (string, error) {
		u, err := user.LookupId(id)
		if err != nil {
			return "", err
		}
		return u.Username, nil
	})
}

// groupName is userName for a group.
func groupName(id int) string {
	return accountName(&groupNames, id, func(id string) (string, error) {
		g, err := user.LookupGroupId(id)
		if err != nil {
			return "", err
		}
		return g.Name, nil
	})
}

func accountName(known *sync.Map, id int, find func(id string) (string, error)) string {
	if name, ok := known.Load(id); ok {
		return name.(string)
	}
	name := strconv.Itoa(id)
	if found, err := find(name); err == nil && found != "" {
		name = strings.ToValidUTF8(found, "\uFFFD")
	}
	known.Store(id, name)
	return name
}
