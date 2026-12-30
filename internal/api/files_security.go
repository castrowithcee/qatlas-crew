package api

import "maps"

// Methods that read and change what a machine with Windows keeps about who may do what with an entry: its owner, its
// attributes and its access list. They are for Windows what those in files_permissions.go are for the others.
// MethodFilesSecuritySet starts a job as MethodFilesPermissionsSet does. A server without proto.CapFilesSecurity lacks
// them, and one that is not on Windows refuses them.
const (
	MethodFilesSecurityRead = "files.security.read" // FilesPermissionsRead, FilesSecurity
	MethodFilesSecuritySet  = "files.security.set"  // FilesSecuritySet, FileJobStarted
)

// MaxAccessChanges is how many entries of an access list one request adds, and how many it removes.
const MaxAccessChanges = 1000

// The attributes of an entry of Windows.
const (
	AttributeReadOnly = "read_only"
	AttributeHidden   = "hidden"
	AttributeSystem   = "system"
)

// The levels of an AccessEntry. AccessSpecial is every set of rights that is none of the others.
const (
	AccessRead    = "read"
	AccessModify  = "modify"
	AccessFull    = "full"
	AccessSpecial = "special"
)

// The bits that say what an AccessEntry of a folder is for: the files and folders in it, or with ScopeOnce only those
// directly in it. ScopeNotHere leaves the folder itself out. Without a bit it is for the folder alone.
const (
	ScopeFiles   = 1
	ScopeFolders = 2
	ScopeOnce    = 4
	ScopeNotHere = 8

	ScopeEverything = ScopeFiles | ScopeFolders
)

// What FilesSecuritySet.Inherit does with what an entry has from its folder.
const (
	InheritOn  = "on"  // take it over, now and later
	InheritOff = "off" // take nothing over any more, and keep what is there as entries of its own
)

// FilesSecurity are the entries in the order asked for.
type FilesSecurity struct {
	Entries []EntrySecurity `json:"entries"`
	// Lists are the access lists. Entries that have the same one share it.
	Lists [][]AccessEntry `json:"lists"`
}

// EntrySecurity is what Windows keeps of one entry, or of a link itself. Its names are untrusted.
type EntrySecurity struct {
	Kind string `json:"kind,omitempty"`
	// Revision names this state for FilesSecuritySet.
	Revision   string   `json:"revision,omitempty"`
	Owner      string   `json:"owner,omitempty"`
	Attributes []string `json:"attributes,omitempty"`
	// List is the place in FilesSecurity.Lists.
	List int `json:"list"`
	// Open says that there is no list, so that everybody may do everything. An empty list lets nobody in.
	Open     bool   `json:"open,omitempty"`
	Inherits bool   `json:"inherits,omitempty"` // it takes over what its folder passes on
	Reason   string `json:"reason,omitempty"`   // why nothing is known
}

// AccessEntry is an entry of an access list.
type AccessEntry struct {
	// SID is whom it is about, empty for a kind of entry that Crew cannot read. Account is the name, which is untrusted,
	// or the SID again.
	SID     string `json:"sid,omitempty"`
	Account string `json:"account,omitempty"`
	Deny    bool   `json:"deny,omitempty"`
	Level   string `json:"level"`
	Rights  uint32 `json:"rights"` // as Windows numbers them
	Scope   uint32 `json:"scope,omitempty"`
	// Inherited says that it comes from the folder, where alone it can change.
	Inherited bool `json:"inherited,omitempty"`
	// Fixed marks one with a condition or of a kind Crew cannot read. It can go, but not change.
	Fixed bool `json:"fixed,omitempty"`
	// Raw names the entry for FilesSecuritySet.Remove. One that is inherited has none.
	Raw []byte `json:"raw,omitempty"`
}

// FilesSecuritySet changes Entries, but none that is not as it was read. A link among them is changed itself. What lies
// in a folder and takes rights over from it gets the new ones as well. No link is followed on the way.
type FilesSecuritySet struct {
	FilesAt
	Entries []SecurityEntry `json:"entries"`
	// Owner is a name or a SID, empty to keep the present one.
	Owner string `json:"owner,omitempty"`
	// Set and Clear are attributes.
	Set   []string `json:"set,omitempty"`
	Clear []string `json:"clear,omitempty"`
	// Remove holds AccessEntry.Raw. An entry that lacks one stays as it is.
	Remove [][]byte    `json:"remove,omitempty"`
	Add    []AccessNew `json:"add,omitempty"`
	// Inherit is one of the constants above, empty to leave it as it is.
	Inherit string `json:"inherit,omitempty"`
	// Inside changes everything the folders hold in the same way.
	Inside bool `json:"inside,omitempty"`
}

// SecurityEntry is an entry with the EntrySecurity.Revision it was read with.
type SecurityEntry struct {
	Path     string `json:"path"`
	Revision string `json:"revision"`
}

// AccessNew is a new entry of an access list.
type AccessNew struct {
	Account string `json:"account"` // a name or a SID
	Deny    bool   `json:"deny,omitempty"`
	Level   string `json:"level"`
	Scope   uint32 `json:"scope,omitempty"`
}

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.FilesSecurity.entries":    "one for each path, in the order asked for",
		"api.FilesSecurity.lists":      "the access lists, which the entries share",
		"api.EntrySecurity.kind":       "file, dir, or link for a link itself",
		"api.EntrySecurity.revision":   "names this state, for files.security.set",
		"api.EntrySecurity.owner":      "name of the owner, or the SID of one without a name",
		"api.EntrySecurity.attributes": "attributes the entry has",
		"api.EntrySecurity.list":       "place of the access list in lists",
		"api.EntrySecurity.open":       "there is no list, so everybody may do everything; an empty list lets nobody in",
		"api.EntrySecurity.inherits":   "the entry takes over what its folder passes on",
		"api.EntrySecurity.reason":     "why the entry cannot be read",
		"api.AccessEntry.sid":          "SID of the user or group, none for a kind of entry that cannot be read",
		"api.AccessEntry.account":      "name of the user or group, or the SID of one without a name",
		"api.AccessEntry.deny":         "the entry takes the rights away instead of giving them",
		"api.AccessEntry.level":        "the usual set of rights that rights is, or special",
		"api.AccessEntry.rights":       "the rights as Windows numbers them",
		"api.AccessEntry.scope":        scopeDoc,
		"api.AccessEntry.inherited":    "the entry comes from the folder and can only change there",
		"api.AccessEntry.fixed":        "the entry can be removed, but not changed",
		"api.AccessEntry.raw":          "the entry as Windows stores it, to remove it",
		"api.FilesSecuritySet.entries": "the entries, 5000 at most",
		"api.FilesSecuritySet.owner":   "name or SID of the new owner, none to keep the present one",
		"api.FilesSecuritySet.set":     "attributes to give",
		"api.FilesSecuritySet.clear":   "attributes to take",
		"api.FilesSecuritySet.remove":  "raw of the entries of the access list to remove, 1000 at most",
		"api.FilesSecuritySet.add":     "new entries of the access list, 1000 at most",
		"api.FilesSecuritySet.inherit": "on takes over what the folder passes on, off keeps it as entries of its own",
		"api.FilesSecuritySet.inside":  "also everything the folders hold, without following links",
		"api.SecurityEntry.path":       "path of the entry",
		"api.SecurityEntry.revision":   "what files.security.read said; an entry that has changed since stays as it is",
		"api.AccessNew.account":        "name or SID of the user or group",
		"api.AccessNew.deny":           "take the rights away instead of giving them",
		"api.AccessNew.level":          "the rights: read, modify or full",
		"api.AccessNew.scope":          scopeDoc,
	})
	attributes := []string{AttributeReadOnly, AttributeHidden, AttributeSystem}
	levels := []string{AccessRead, AccessModify, AccessFull}
	maps.Copy(values, map[string][]string{
		"api.EntrySecurity.kind":       {FileKindFile, FileKindDir, FileKindLink},
		"api.EntrySecurity.attributes": attributes,
		"api.AccessEntry.level":        append(levels[:3:3], AccessSpecial),
		"api.FilesSecuritySet.set":     attributes,
		"api.FilesSecuritySet.clear":   attributes,
		"api.FilesSecuritySet.inherit": {InheritOn, InheritOff},
		"api.AccessNew.level":          levels,
	})
}

const scopeDoc = "of a folder: 1 for the files in it, 2 for the folders in it, 4 for only what is directly in it, " +
	"8 to leave out the folder itself"
