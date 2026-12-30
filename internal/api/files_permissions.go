package api

import "maps"

// Methods that read and change owner, group and permissions on a machine with Linux or macOS. MethodFilesPermissionsSet
// starts a job, which files.job.read follows and files.job.end stops. Only the connection that started it knows the
// job, which ends with it. What it has changed stays. A server without proto.CapFilesPermissions lacks them, and one on
// Windows refuses all but MethodFilesPermissionsAccounts, which there names the users and local groups.
const (
	MethodFilesPermissionsRead     = "files.permissions.read"     // FilesPermissionsRead, FilesPermissions
	MethodFilesPermissionsAccounts = "files.permissions.accounts" // FilesAccounts
	MethodFilesPermissionsSet      = "files.permissions.set"      // FilesPermissionsSet, FileJobStarted
)

// MaxPermissionPaths is how many paths one request names.
const MaxPermissionPaths = 5000

// The bits of EntryPermissions.Mode that ModeChange does not take.
const (
	ModeSetuid = 0o4000
	ModeSetgid = 0o2000
	ModeSticky = 0o1000
)

// FilesPermissionsRead asks about the entries Paths. FilesAt.Path is not used.
type FilesPermissionsRead struct {
	FilesAt
	Paths []string `json:"paths"`
}

// FilesPermissions are the entries in the order asked for.
type FilesPermissions struct {
	Entries []EntryPermissions `json:"entries"`
	// Sudo says that the machine has sudo, for what the rights of the server are not enough for.
	Sudo bool `json:"sudo,omitempty"`
}

// EntryPermissions are those of one entry. Its names are untrusted.
type EntryPermissions struct {
	Kind  string `json:"kind,omitempty"`
	Mode  uint32 `json:"mode,omitempty"`
	Owner string `json:"owner,omitempty"`
	Group string `json:"group,omitempty"`
	// Own says that the entry belongs to the user of the server.
	Own    bool   `json:"own,omitempty"`
	Reason string `json:"reason,omitempty"` // why nothing is known
}

// FilesAccounts are the users and groups of the machine, as far as it tells. The names are untrusted.
type FilesAccounts struct {
	Users  []string `json:"users"`
	Groups []string `json:"groups"`
}

// FilesPermissionsSet changes the entries Paths. FilesAt.Path is not used. Links are left out.
type FilesPermissionsSet struct {
	FilesAt
	Paths []string `json:"paths"`
	// Owner and Group are names or numbers, empty to keep the present ones.
	Owner string `json:"owner,omitempty"`
	Group string `json:"group,omitempty"`
	// Folders and Files change the permissions of each kind.
	Folders *ModeChange `json:"folders,omitempty"`
	Files   *ModeChange `json:"files,omitempty"`
	// Inside takes in everything the folders hold.
	Inside bool `json:"inside,omitempty"`
	// Sudo lets sudo help where the rights of the server are not enough. It has to be open on the connection.
	Sudo bool `json:"sudo,omitempty"`
}

// ModeChange sets some of the bits 0777 and clears others. The rest stay, and so do setuid, setgid and sticky.
type ModeChange struct {
	Set   uint32 `json:"set,omitempty"`
	Clear uint32 `json:"clear,omitempty"`
}

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.FilesPermissionsRead.paths":  "paths of the entries, 5000 at most",
		"api.FilesPermissions.entries":    "one for each path, in the order asked for",
		"api.FilesPermissions.sudo":       "sudo can help on this machine where the rights of the server are not enough",
		"api.EntryPermissions.kind":       "file, dir, link or other",
		"api.EntryPermissions.mode":       "permissions as on Unix, with 04000 for setuid, 02000 for setgid and 01000 for sticky",
		"api.EntryPermissions.owner":      "name of the owner, or the number of one without a name",
		"api.EntryPermissions.group":      "name of the group, or the number of one without a name",
		"api.EntryPermissions.own":        "the entry belongs to the user of the server",
		"api.EntryPermissions.reason":     "why the entry cannot be read",
		"api.FilesAccounts.users":         "names of the users, untrusted",
		"api.FilesAccounts.groups":        "names of the groups, untrusted",
		"api.FilesPermissionsSet.paths":   "paths of the entries, 5000 at most; links are left out",
		"api.FilesPermissionsSet.owner":   "name or number of the new owner, none to keep the present one",
		"api.FilesPermissionsSet.group":   "name or number of the new group, none to keep the present one",
		"api.FilesPermissionsSet.folders": "change of the permissions of folders",
		"api.FilesPermissionsSet.files":   "change of the permissions of everything else",
		"api.FilesPermissionsSet.inside":  "also everything the folders hold, without following links",
		"api.FilesPermissionsSet.sudo":    "let the sudo that is open on this connection help where the rights of the server are not enough",
		"api.ModeChange.set":              "permissions to give, bits of 0777",
		"api.ModeChange.clear":            "permissions to take, bits of 0777",
		"api.FileJob.no_rights":           "of files.permissions.set and files.copy: the rights of the server were not enough, sudo may help",
	})
	maps.Copy(values, map[string][]string{"api.EntryPermissions.kind": fileKinds})
}
