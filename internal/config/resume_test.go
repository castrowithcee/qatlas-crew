package config

import "testing"

func TestResumeSettings(t *testing.T) {
	if r := Default().Resume; !r.ResumeAgents || r.ResumeAgentsDelay != 100 {
		t.Errorf("default %+v", r)
	}
	cfg, probs := Parse("config.yaml", []byte("format: 1\nresume_agents: false\nresume_agents_delay_ms: 0\n"))
	if len(probs) != 0 || cfg.Resume.ResumeAgents || cfg.Resume.ResumeAgentsDelay != 0 {
		t.Errorf("%+v, %v", cfg.Resume, probs)
	}
	for _, wrong := range []string{"resume_agents: maybe", "resume_agents_delay_ms: -1", "resume_agents_delay_ms: 60001",
		"resume_agents_delay_ms: soon"} {
		cfg, probs = Parse("config.yaml", []byte("format: 1\n"+wrong+"\n"))
		if len(probs) != 1 || probs[0].Line != 2 || cfg.Resume != DefaultResume() {
			t.Errorf("%s: %+v, %v", wrong, cfg.Resume, probs)
		}
	}
}
