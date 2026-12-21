package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestCompletion(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		t.Run(shell, func(t *testing.T) {
			var out, stderr bytes.Buffer
			app := App{Err: &stderr}
			app.Terminal.Out = &out
			if code := app.Run(t.Context(), []string{"completion", shell}); code != 0 || stderr.Len() != 0 {
				t.Fatal(code, stderr.String())
			}
			for _, word := range strings.Fields(usage) {
				if strings.HasPrefix(word, "--") && !strings.Contains(out.String(), strings.TrimPrefix(word, "--")) {
					t.Errorf("missing %s", word)
				}
			}
			if strings.Contains(out.String(), "smartctl") || strings.Contains(out.String(), "sudo") {
				t.Fatal("completion should run offline")
			}
		})
	}
}
func TestInvalidCompletion(t *testing.T) {
	for _, args := range [][]string{{"completion"}, {"completion", "unknown"}, {"completion", "bash", "/dev/sda"}} {
		var out, stderr bytes.Buffer
		app := App{Err: &stderr}
		app.Terminal.Out = &out
		if code := app.Run(t.Context(), args); code != 4 || out.Len() != 0 || !strings.Contains(stderr.String(), "bash|zsh|fish") {
			t.Fatal(args, code, out.String(), stderr.String())
		}
	}
}
