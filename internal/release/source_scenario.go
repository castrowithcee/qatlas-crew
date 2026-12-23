//go:build qcrew_update_test

package release

import "os"

// source lets the update scenario name a local release server and a key made for the run. No release is built with
// the tag of this file.
func source() (api, key string) {
	return os.Getenv("QCREW_UPDATE_TEST_API"), os.Getenv("QCREW_UPDATE_TEST_KEY")
}
