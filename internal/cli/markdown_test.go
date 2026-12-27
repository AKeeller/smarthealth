package cli

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestMarkdownConflictsWithJSON(t *testing.T) {
	for _, args := range []string{"--markdown --json", "--json --markdown /dev/sda", "--from-file - --markdown --json"} {
		in := strings.NewReader("unread")
		got := runCLI(t, App{In: in}, strings.Fields(args)...)
		if got.code != 4 || got.out != "" || in.Len() != len("unread") ||
			!strings.Contains(got.stderr, "--markdown") || !strings.Contains(got.stderr, "--json") {
			t.Errorf("%s: %+v", args, got)
		}
	}
}

func TestMarkdownPartialScan(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	app := App{}
	app.Terminal.Color = true
	app.Terminal.Width = 20
	app.Client.Run = func(_ context.Context, args ...string) ([]byte, int, error) {
		switch strings.Join(args, " ") {
		case "--scan-open -j":
			return []byte(`{"devices":[{"name":"/dev/sda"},null,{"name":"/dev/sdb"}]}`), 0, nil
		case "-a -j /dev/sda":
			return []byte(`{"smartctl":{"exit_status":2}}`), 2, nil
		case "-a -j /dev/sdb":
			raw, err := os.ReadFile("../../testdata/fixtures/failing.json")
			return raw, 0, err
		default:
			t.Fatal(args)
			return nil, 0, nil
		}
	}
	got := runCLI(t, app, "--markdown")
	if got.code != 2 || !strings.Contains(got.stderr, "invalid scan entry") || strings.Contains(got.out, "\033") {
		t.Fatal(got)
	}
	for _, want := range []string{
		"**Incomplete scan**", "| /dev/sda | **UNKNOWN** | UNAVAILABLE |", "| /dev/sdb | **CRITICAL** | COMPLETE | 102°F |",
		"## /dev/sda", "## /dev/sdb", "| Pending sectors | 24 | CRITICAL |", "cannot open device", "Back up important data",
	} {
		if !strings.Contains(got.out, want) {
			t.Errorf("missing %q in\n%s", want, got.out)
		}
	}
}
