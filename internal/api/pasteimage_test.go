package api

import "testing"

// The cases follow herdr (src/platform/linux.rs,
// image_signatures_match_only_their_format).
func TestImageType(t *testing.T) {
	bmp := make([]byte, 26)
	copy(bmp, "BM")
	bmp[10] = 26
	for data, want := range map[string]string{
		"\x89PNG\r\n\x1a\n...":             "png",
		"\xff\xd8\xff\xe0":                 "jpg",
		"GIF87a...":                        "gif",
		"GIF89a...":                        "gif",
		"RIFF\x10\x00\x00\x00WEBPVP8 ":     "webp",
		string(bmp):                        "bmp",
		"# Tasks":                          "",
		"":                                 "",
		"RIFF but not webp":                "",
		"BM text is not a bitmap":          "",
		"BM text is not a bitmap, really.": "",
		"<svg></svg>":                      "",
	} {
		if got := ImageType([]byte(data)); got != want {
			t.Errorf("%q: %q, want %q", data, got, want)
		}
	}
}
