package store

import "os"

// shortcut: the owner is not read on Windows, where the folder lies in the user
// profile, upgrade when a home outside of it is supported.
func ownedByUser(os.FileInfo) bool { return true }
