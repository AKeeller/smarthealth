package cli

import (
	"context"
	"encoding/json"
	"os"
	"smarthealth/internal/smartctl"
	"strings"
	"testing"
)

func TestApp(t *testing.T) {
	var buf strings.Builder
	app := App{Err: &buf}
	app.Terminal.Out = &buf
	app.Terminal.Color = true
	app.Client = smartctl.Client{Run: func(ctx context.Context, args ...string) ([]byte, int, error) {
		switch args[len(args)-1] {
		case "-j":
			return []byte(`{"devices":[]}`), 0, nil
		case "/dev/a":
			return []byte(`{"smartctl":{"messages":[{"string":"Permission denied"}]}}`), 2, nil
		case "/dev/b":
			if args[2] != "-d" || args[3] != "sat" {
				t.Fatal(args)
			}
			b, err := os.ReadFile("../../testdata/fixtures/failing.json")
			return b, 0, err
		default:
			return []byte("bad"), 0, nil
		}
	}}
	for _, tc := range []struct {
		args  string
		code  int
		match string
	}{
		{"--help", 0, "Usage"}, {"--version", 0, "commit"}, {"--timeout 0", 4, "positive"}, {"--summary --json", 4, "separately"}, {"--json", 3, "scan_error"}, {"--no-color /dev/a", 3, "permission denied"}, {"--no-color /dev/x", 3, "invalid"}, {"--warnings-only --no-color -d sat /dev/b", 2, "Pending sectors"}, {"--json -d sat /dev/a /dev/b", 2, "CRITICAL"},
	} {
		buf.Reset()
		code := app.Run(t.Context(), strings.Fields(tc.args))
		s := buf.String()
		if code != tc.code || !strings.Contains(s, tc.match) || strings.Contains(s, "\033") {
			t.Error(tc, code, s)
		}
		if strings.HasPrefix(tc.args, "--json") {
			var o output
			if json.Unmarshal([]byte(s), &o) != nil || o.Schema != 1 || code == 2 && (len(o.Devices) != 2 || o.Devices[0].Health != "UNKNOWN") {
				t.Error(s)
			}
		}
		if strings.Contains(tc.args, "--warnings") && strings.Contains(s, "SMART health") {
			t.Error(s)
		}
	}
}
