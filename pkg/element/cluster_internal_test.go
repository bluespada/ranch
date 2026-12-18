package element

import "testing"

func TestTruncateWidthKeepsClusters(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		width int
		want  string
	}{
		{"should_keep_a_zwj_cluster_before_the_next_run", "👨‍👩‍👧‍👦x", 2, "👨‍👩‍👧‍👦"},
		{"should_keep_an_emoji_modifier_cluster", "👍🏽👍🏽", 2, "👍🏽"},
		{"should_keep_a_variation_selector_cluster", "❤\uFE0Fx", 2, "❤\uFE0F"},
		{"should_stop_before_a_wide_cluster_that_does_not_fit", "ab👍🏽", 3, "ab"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := truncateWidth(tc.in, tc.width); got != tc.want {
				t.Fatalf("truncateWidth(%q, %d) = %q, want %q", tc.in, tc.width, got, tc.want)
			}
		})
	}
}

func TestInputLineWindowKeepsClusterColumns(t *testing.T) {
	line := "👨‍👩‍👧‍👦x"
	view := inputLineWindow(line, 8, 10, false)
	if view.text != line || view.cursorCol != 3 {
		t.Fatalf("inputLineWindow(end) = {%q, %d}, want {%q, 3}", view.text, view.cursorCol, line)
	}
	inside := inputLineWindow(line, 1, 10, false)
	if inside.cursorCol != 2 {
		t.Fatalf("inputLineWindow(inside cluster) cursorCol = %d, want 2", inside.cursorCol)
	}
	clipped := inputLineWindow("👨‍👩‍👧‍👦x", 8, 2, false)
	if clipped.text != "x" || clipped.cursorCol != 1 {
		t.Fatalf("inputLineWindow(clipped) = {%q, %d}, want {\"x\", 1}", clipped.text, clipped.cursorCol)
	}
	window := inputLineWindow("abcdefghij👨‍👩‍👧‍👦klmnopqrst", 10, 9, false)
	if window.text != "...j👨‍👩‍👧‍👦..." || window.cursorCol != 4 {
		t.Fatalf("inputLineWindow(window) = {%q, %d}, want {...j<family>..., 4}", window.text, window.cursorCol)
	}
}
