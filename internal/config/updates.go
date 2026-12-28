package config

import "go.yaml.in/yaml/v3"

// The values of update_channel. Preview takes release candidates and stable releases, the newer one.
const (
	ChannelStable  = "stable"
	ChannelPreview = "preview"
)

// PreviewChannel reports whether release candidates are taken too.
func (c Config) PreviewChannel() bool { return c.UpdateChannel == ChannelPreview }

// AutoUpdates reports whether new versions are installed by themselves, which needs the look for them.
func (c Config) AutoUpdates() bool { return c.UpdateAuto && c.UpdateCheck }

func knownChannel(s string) bool { return s == ChannelStable || s == ChannelPreview }

// setUpdate takes the settings of updates other than update_check.
func (c *Config) setUpdate(name string, v *yaml.Node) string {
	switch name {
	case "update_channel":
		return setOneOf(name, v, &c.UpdateChannel, knownChannel, `"stable" or "preview"`)
	case "update_auto":
		return setSwitch(name, v, &c.UpdateAuto)
	}
	return unknownSetting
}
