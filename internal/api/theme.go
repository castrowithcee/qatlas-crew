package api

import "maps"

// MethodClientTheme reports the colors of the client's own terminal. A report
// replaces the one before. The programs of all panes see the colors of the
// client that acted last. A report that names nothing changes nothing.
const MethodClientTheme = "client.theme" // ClientTheme, -

// Appearances for ClientTheme.Scheme.
const (
	SchemeDark  = "dark"
	SchemeLight = "light"
)

// ClientTheme is what the client knows of its terminal's colors, each written
// as "#rrggbb". A terminal may answer only a part.
type ClientTheme struct {
	Foreground string           `json:"foreground,omitempty"`
	Background string           `json:"background,omitempty"`
	Cursor     string           `json:"cursor,omitempty"`
	Palette    map[uint8]string `json:"palette,omitempty"`
	Scheme     string           `json:"scheme,omitempty"`
}

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.ClientTheme.foreground": `default text color, "#rrggbb"`,
		"api.ClientTheme.background": `default background color, "#rrggbb"`,
		"api.ClientTheme.cursor":     `cursor color, "#rrggbb"`,
		"api.ClientTheme.palette":    `known palette colors by index 0 to 255, "#rrggbb"`,
		"api.ClientTheme.scheme":     "appearance of the terminal: dark or light",
	})
}
