package config

import "testing"

func TestCursorSettings(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\n"))
	if len(probs) != 0 || cfg.Cursor != (CursorSettings{Host: CursorAuto}) {
		t.Errorf("defaults: %+v %v", cfg.Cursor, probs)
	}
	cfg, probs = Parse("config.yaml", []byte("format: 1\nhost_cursor: drawn\n"+
		"reveal_hidden_cursor_for_cjk_ime: true\nswitch_ascii_input_source_in_prefix: true\n"))
	if len(probs) != 0 || cfg.Cursor != (CursorSettings{Host: CursorDrawn, RevealHidden: true, ASCIIInPrefix: true}) {
		t.Errorf("set: %+v %v", cfg.Cursor, probs)
	}
	cfg, probs = Parse("config.yaml", []byte("format: 1\nhost_cursor: block\n"))
	if len(probs) != 1 || cfg.Cursor.Host != CursorAuto {
		t.Errorf("wrong: %+v %v", cfg.Cursor, probs)
	}
}
