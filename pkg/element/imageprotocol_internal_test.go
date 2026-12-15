package element

import "testing"

func envFrom(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestResolveImageCapability(t *testing.T) {
	tests := []struct {
		name         string
		values       map[string]string
		terminal     bool
		override     ImageProtocol
		wantProtocol ImageProtocol
		wantCells    bool
	}{
		{
			name:         "kitty_window_detects_placeholder_support",
			values:       map[string]string{"KITTY_WINDOW_ID": "1"},
			terminal:     true,
			wantProtocol: ImageProtocolKitty,
			wantCells:    true,
		},
		{
			name:         "ghostty_detects_placeholder_support",
			values:       map[string]string{"TERM_PROGRAM": "ghostty"},
			terminal:     true,
			wantProtocol: ImageProtocolKitty,
			wantCells:    true,
		},
		{
			name:         "wezterm_speaks_kitty_without_placeholders",
			values:       map[string]string{"WEZTERM_PANE": "1"},
			terminal:     true,
			wantProtocol: ImageProtocolKitty,
			wantCells:    false,
		},
		{
			name:         "tmux_falls_back_to_blocks",
			values:       map[string]string{"TMUX": "1", "KITTY_WINDOW_ID": "1"},
			terminal:     true,
			wantProtocol: ImageProtocolHalfBlock,
			wantCells:    false,
		},
		{
			name:         "plain_terminal_falls_back_to_blocks",
			values:       map[string]string{"TERM": "xterm-256color"},
			terminal:     true,
			wantProtocol: ImageProtocolHalfBlock,
			wantCells:    false,
		},
		{
			name:         "a_pipe_falls_back_to_blocks",
			values:       map[string]string{"KITTY_WINDOW_ID": "1"},
			terminal:     false,
			wantProtocol: ImageProtocolHalfBlock,
			wantCells:    false,
		},
		{
			name:         "env_override_forces_kitty",
			values:       map[string]string{ImageProtocolEnv: "kitty"},
			terminal:     false,
			wantProtocol: ImageProtocolKitty,
			wantCells:    true,
		},
		{
			name:         "env_override_forces_blocks",
			values:       map[string]string{ImageProtocolEnv: "blocks", "KITTY_WINDOW_ID": "1"},
			terminal:     true,
			wantProtocol: ImageProtocolHalfBlock,
			wantCells:    false,
		},
		{
			name:         "env_override_forces_none",
			values:       map[string]string{ImageProtocolEnv: "none"},
			terminal:     true,
			wantProtocol: ImageProtocolNone,
			wantCells:    false,
		},
		{
			name:         "unknown_env_override_resolves_to_none",
			values:       map[string]string{ImageProtocolEnv: "sixel"},
			terminal:     true,
			wantProtocol: ImageProtocolNone,
			wantCells:    false,
		},
		{
			name:         "options_override_wins_over_the_environment",
			values:       map[string]string{ImageProtocolEnv: "none"},
			terminal:     true,
			override:     ImageProtocolKitty,
			wantProtocol: ImageProtocolKitty,
			wantCells:    true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := resolveImageCapability(envFrom(test.values), test.terminal, test.override)
			if got.Protocol != test.wantProtocol {
				t.Fatalf("Protocol = %v, want %v", got.Protocol, test.wantProtocol)
			}
			if got.Placeholders != test.wantCells {
				t.Fatalf("Placeholders = %v, want %v", got.Placeholders, test.wantCells)
			}
		})
	}
}
