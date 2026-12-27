package config

import "testing"

func TestPreviewPort(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\n"))
	if len(probs) != 0 || cfg.Preview.Port != 0 {
		t.Errorf("default: %+v %v", cfg.Preview, probs)
	}
	cfg, probs = Parse("config.yaml", []byte("format: 1\npreview_port: 9000\n"))
	if len(probs) != 0 || cfg.Preview.Port != 9000 {
		t.Errorf("set: %+v %v", cfg.Preview, probs)
	}
	for _, wrong := range []string{"-1", "65536", "auto"} {
		cfg, probs = Parse("config.yaml", []byte("format: 1\npreview_port: "+wrong+"\n"))
		if len(probs) != 1 || cfg.Preview.Port != 0 {
			t.Errorf("%s: %+v %v", wrong, cfg.Preview, probs)
		}
	}
}
