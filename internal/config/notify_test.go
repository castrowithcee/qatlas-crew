package config

import (
	"strings"
	"testing"
)

func TestNotifySettings(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte(`format: 1
notify_delivery: system
notify_sound: true
notify_sound_done_path: done.wav
notify_sound_agents:
  codex: off
  claude: default
`))
	n := cfg.Notify
	if len(probs) != 0 || n.Delivery != DeliverySystem || n.SoundDonePath != "done.wav" ||
		n.SoundFor("codex") || !n.SoundFor("claude") {
		t.Errorf("got %+v, %v", n, probs)
	}
	def := Default().Notify
	if def.Delivery != DeliveryOff || def.SoundFor("claude") {
		t.Errorf("not off by default: %+v", def)
	}
	cfg, probs = Parse("config.yaml", []byte(`format: 1
notify_delivery: herdr
notify_sound: maybe
notify_sound_path: ""
notify_sound_agents:
  codex: loud
`))
	if len(probs) != 4 || cfg.Notify.Delivery != DeliveryOff || cfg.Notify.SoundAgents != nil {
		t.Errorf("got %+v, %v", cfg.Notify, probs)
	}
}

func TestCopiedSettings(t *testing.T) {
	for file, want := range map[string]struct {
		on       bool
		at       Position
		problems int
	}{
		"": {true, BottomCenter, 0},
		"notify_copied: false\nnotify_copied_position: top-right\n": {false, TopRight, 0},
		"notify_copied: maybe\nnotify_copied_position: middle\n":    {true, BottomCenter, 2},
	} {
		cfg, probs := Parse("config.yaml", []byte("format: 1\n"+file))
		if n := cfg.Notify; n.Copied != want.on || n.CopiedPosition != want.at || len(probs) != want.problems {
			t.Errorf("%q: got %+v, %v", file, n, probs)
		}
	}
}

func TestWhenAndWhereAMessageShows(t *testing.T) {
	for line, reason := range map[string]string{
		"notify_delay_seconds: -1":       "from 0 to 3600",
		"notify_delay_seconds: 3601":     "from 0 to 3600",
		"notify_position: bottom-center": `"bottom-right"`,
	} {
		c, probs := Parse("config.yaml", []byte("format: 1\n"+line+"\n"))
		if len(probs) != 1 || probs[0].Line != 2 || !strings.Contains(probs[0].Msg, reason) {
			t.Errorf("%s: %v", line, probs)
		}
		if c.Notify.DelaySeconds != 1 || c.Notify.Position != BottomRight {
			t.Errorf("%s: a wrong value is in use", line)
		}
	}
	c, probs := Parse("config.yaml", []byte("format: 1\nnotify_delay_seconds: 0\nnotify_position: top-left\n"))
	if len(probs) != 0 || c.Notify.DelaySeconds != 0 || c.Notify.Position != TopLeft {
		t.Errorf("set %+v %v", c.Notify, probs)
	}
}
