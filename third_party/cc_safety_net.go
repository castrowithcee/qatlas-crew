// Package thirdparty embeds the parts of the third party sources that qcrew ships as files.
package thirdparty

import "embed"

// CCSafetyNet holds the license of cc-safety-net and the built program its hook runs.
//
//go:embed cc-safety-net/LICENSE cc-safety-net/dist/bin
var CCSafetyNet embed.FS
