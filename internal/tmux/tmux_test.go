package tmux

import "testing"

func TestEsClaude(t *testing.T) {
	for cmd, quiero := range map[string]bool{
		"claude": true, "2.1.334": true, "10.0.1": true, // macOS: el proceso se llama como su versión
		"zsh": false, "bash": false, "node": false, "2.1": false, "v2.1.334": false, "": false,
	} {
		if EsClaude(cmd) != quiero {
			t.Errorf("EsClaude(%q) = %v", cmd, !quiero)
		}
	}
}
