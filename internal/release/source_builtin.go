//go:build !qcrew_update_test

package release

// source returns where releases come from and who signs them.
func source() (api, key string) { return repositoryAPI, releaseKey }
