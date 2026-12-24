// How an image is recognized follows herdr (src/platform/linux.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package api

import (
	"bytes"
	"encoding/binary"
	"maps"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// MethodPanePasteImage sends an image in parts to a pane the client shows.
	// They come in order, one image at a time on a connection. The server
	// answers the last one once it has pasted the path of the file.
	MethodPanePasteImage = "pane.paste_image" // PanePasteImage, -
	// MaxPasteImage is the size of the largest image in bytes.
	MaxPasteImage = 16 << 20
)

// PanePasteImage is the part of an image that starts at Offset. The part at 0
// starts a new image, tells by its content what kind it is, and drops an earlier
// one that is not complete.
type PanePasteImage struct {
	Pane   state.ID `json:"pane"`
	Size   int      `json:"size"`
	Offset int      `json:"offset"`
	Data   []byte   `json:"data"`
}

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.PanePasteImage.pane":   "pane that gets the path of the file, one the client shows",
		"api.PanePasteImage.size":   "size of the whole image in bytes, at most 16 MiB",
		"api.PanePasteImage.offset": "where the part starts, 0 for a new image",
		"api.PanePasteImage.data":   "bytes of the part, base64",
	})
}

// ImageType tells by its content which kind of image data is, as the extension
// of a file, "" for none an agent can read.
func ImageType(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		return "jpg"
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		return "gif"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "webp"
	case len(data) >= 26 && string(data[:2]) == "BM":
		if at := binary.LittleEndian.Uint32(data[10:]); at >= 26 && uint64(at) <= uint64(len(data)) {
			return "bmp"
		}
	}
	return ""
}
