package element

import "testing"

func TestSingleLineText(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		width int
		want  bool
	}{
		{name: "plain line fits", text: "hello world", width: 20, want: true},
		{name: "plain line exact fit", text: "hello world", width: 11, want: true},
		{name: "line too wide", text: "hello world", width: 5, want: false},
		{name: "empty", text: "", width: 10, want: false},
		{name: "zero width", text: "hello", width: 0, want: false},
		{name: "newline", text: "hello\nworld", width: 20, want: false},
		{name: "leading space", text: " hello", width: 10, want: false},
		{name: "trailing space", text: "hello ", width: 10, want: false},
		{name: "double space", text: "hello  world", width: 20, want: false},
		{name: "tab", text: "hello\tworld", width: 20, want: false},
		{name: "non ascii", text: "héllo", width: 20, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := singleLineText(tt.text, tt.width); got != tt.want {
				t.Fatalf("singleLineText(%q, %d) = %v, want %v", tt.text, tt.width, got, tt.want)
			}
		})
	}
}
