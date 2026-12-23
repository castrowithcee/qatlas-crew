package config

import "testing"

func TestNotifySettings(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte(`format: 1
notify_delivery: system
notify_sound: true
notify_sound_done_path: done.wav
notify_sound_agents:
  codex: off
  claude: default
notify_copied: false
notify_copied_position: top-right
`))
	n := cfg.Notify
	if len(probs) != 0 || n.Delivery != DeliverySystem || n.SoundDonePath != "done.wav" ||
		n.SoundFor("codex") || !n.SoundFor("claude") || n.Copied || n.CopiedPosition != TopRight {
		t.Errorf("got %+v, %v", n, probs)
	}
	def := Default().Notify
	if def.Delivery != DeliveryOff || def.SoundFor("claude") {
		t.Errorf("not off by default: %+v", def)
	}
	if !def.Copied || def.CopiedPosition != BottomCenter {
		t.Errorf("the hint after copying is not on by default: %+v", def)
	}
	cfg, probs = Parse("config.yaml", []byte(`format: 1
notify_delivery: herdr
notify_sound: maybe
notify_sound_path: ""
notify_sound_agents:
  codex: loud
notify_copied: maybe
notify_copied_position: middle
`))
	if len(probs) != 6 || !cfg.Notify.Copied || cfg.Notify.CopiedPosition != BottomCenter || cfg.Notify.Delivery != DeliveryOff || cfg.Notify.SoundAgents != nil {
		t.Errorf("got %+v, %v", cfg.Notify, probs)
	}
}
