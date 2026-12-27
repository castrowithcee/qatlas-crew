package config

import (
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"
)

const maxPort = 65535

// PreviewSettings say how a client shows files in the browser.
type PreviewSettings struct {
	// Port is that of the preview, 0 for one that the client chooses.
	Port int `yaml:"preview_port"`
}

func (p PreviewSettings) validate() error {
	if p.Port < 0 || p.Port > maxPort {
		return errors.New("preview_port out of range")
	}
	return nil
}

// set takes one setting of previews, unknownSetting for any other.
func (p *PreviewSettings) set(name string, v *yaml.Node) string {
	if name != "preview_port" {
		return unknownSetting
	}
	var port int
	if err := v.Decode(&port); err != nil || port < 0 || port > maxPort {
		return fmt.Sprintf("preview_port must be a whole number from 0 to %d, 0 for an automatic one. "+
			"Fix the value or delete the line to use %d.", maxPort, p.Port)
	}
	p.Port = port
	return ""
}
