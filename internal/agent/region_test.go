package agent

import "testing"

func TestScreenRegionsExtractStructure(t *testing.T) {
	for _, tc := range []struct{ screen, spec, want string }{
		{"old\n\nnew\n", "bottom_lines(2)", "\nnew\n"},
		{"before\n› input\nafter\n", "after_last_prompt_marker", "after\n"},
		{"before\n› input\nafter\n", "before_current_prompt_marker", "before\n"},
		{"before\n› input\nafter\n", "whole_recent_without_current_prompt_marker", ""},
		{"no marker\n", "whole_recent_without_current_prompt_marker", "no marker\n"},
		{"• old\n■ latest\n› input\n", "current_prompt_block_marker", "■ latest"},
		{"• old\n■ latest\n› input\n", "after_current_prompt_block_marker", "■ latest\n› input\n"},
		{"› old\n• new\n", "current_prompt_block_marker", ""},
		{"above\n\n───\nbody\n───\nfooter\n", "above_prompt_box", "above\n\n"},
		{"above\n\n───\nbody\n───\nfooter\n", "last_non_empty_above_prompt_box", "above"},
		{"above\n───\nbody\n───\nfooter\n", "prompt_box_body", "body\n"},
		{"above\n───\nbody\n───\nfooter\n", "after_last_horizontal_rule", "footer\n"},
		{"marker\nold\n\nmiddle\nmarker\nnew\n", "bottom_non_empty_lines(2)", "marker\nnew\n"},
		{"\nmarker\nold\n\nmiddle\nmarker\nnew\n", "top_non_empty_lines(2)", "\nmarker\nold\n"},
		{"a\nb\n", "top_non_empty_lines(9)", "a\nb\n"},
		{"a\nb\n", "bottom_non_empty_lines(9)", "a\nb\n"},
		{"\n \n", "bottom_non_empty_lines(2)", ""},
		{"a\nb\n", " bottom_lines(1) ", "b\n"},
		{"a\nb", "bottom_lines(0)", ""},
		{"a\nb", "nonsense", ""},
		{"no box\n", "above_prompt_box", "no box\n"},
		{"no box\n", "prompt_box_body", ""},
		{"x\n─\ny\n", "after_last_horizontal_rule", "y\n"},
		{"x\n──\ny\n", "after_last_horizontal_rule", "y\n"},
		{"x\n── title\ny\n", "after_last_horizontal_rule", "x\n── title\ny\n"},
		{"x\n─── title\ny\n", "after_last_horizontal_rule", "y\n"},
		{"x\n\u00a0───\u00a0\ny\n", "after_last_horizontal_rule", "y\n"},
	} {
		if got := regionText(Input{Screen: tc.screen}, tc.spec); got != tc.want {
			t.Errorf("%s on %q = %q, want %q", tc.spec, tc.screen, got, tc.want)
		}
	}
}

func TestSplitLinesIsRustLines(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"a", []string{"a"}},
		{"a\n", []string{"a"}},
		{"a\n\n", []string{"a", ""}},
		{"a\r\nb", []string{"a", "b"}},
		{"a\r\n", []string{"a"}},
		{"a\rb\n", []string{"a\rb"}},
		{"a\r", []string{"a\r"}},
		{"\n", []string{""}},
	} {
		got := splitLines(tc.in)
		if len(got) != len(tc.want) {
			t.Errorf("%q: %q, want %q", tc.in, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%q: %q, want %q", tc.in, got, tc.want)
			}
		}
	}
}

func TestOSCRegionsAreNotTrimmedScreens(t *testing.T) {
	in := Input{Screen: "s", OSCTitle: "t", OSCProgress: "p"}
	if regionText(in, "osc_title") != "t" || regionText(in, "osc_progress") != "p" || regionText(in, "whole_recent") != "s" {
		t.Error("regions mixed up")
	}
}
