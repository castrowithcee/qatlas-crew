// Package release updates qcrew: it finds newer releases, verifies and installs them over the running program,
// and makes the transitions that bring stored data of an earlier version up to date. Its tests also check the
// release assets: that they are complete and that the installers install them only with a valid signature and
// checksum. "just install-check" runs that on built assets.
//
// Which repository and which key are trusted is part of the program. No setting, variable or argument changes it,
// because that would bypass the signature.
package release
