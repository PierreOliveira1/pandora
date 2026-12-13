package cli

import "testing"

func TestOnlyAUserTerminalWithoutAIClientVariablesCanConfirm(t *testing.T) {
	tests := []struct {
		name     string
		terminal bool
		env      map[string]string
		want     bool
	}{
		{name: "user terminal", terminal: true, env: map[string]string{}, want: true},
		{name: "no terminal", terminal: false, env: map[string]string{}, want: false},
		{name: "antigravity agent", terminal: true, env: map[string]string{"ANTIGRAVITY_AGENT": "1"}, want: false},
		{name: "claude code", terminal: true, env: map[string]string{"CLAUDECODE": "1"}, want: false},
		{name: "opencode", terminal: true, env: map[string]string{"OPENCODE": "1"}, want: false},
		{name: "codex sandbox", terminal: true, env: map[string]string{"CODEX_SANDBOX": "seatbelt"}, want: false},
		{name: "cursor agent", terminal: true, env: map[string]string{"CURSOR_AGENT": "1"}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(name string) string {
				return tt.env[name]
			}
			if got := confirmsAsUser(tt.terminal, getenv); got != tt.want {
				t.Errorf("confirmsAsUser() = %v, want %v", got, tt.want)
			}
		})
	}
}
