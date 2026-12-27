package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"smarthealth/internal/smartctl"
)

func writeSample(t *testing.T, path string, timestamp, count int64) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/fixtures/nvme.json")
	if err != nil {
		t.Fatal(err)
	}
	o, err := smartctl.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	o["serial_number"] = "SYNTHETIC-01"
	o["local_time"] = map[string]int64{"time_t": timestamp}
	o.Child("nvme_smart_health_information_log")["data_units_written"] = count
	raw, err = json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestDailyWriteInputs(t *testing.T) {
	dir := t.TempDir()
	oldPath, path := filepath.Join(dir, "earlier sample.json"), filepath.Join(dir, "current.json")
	old := writeSample(t, oldPath, 100, 3801802)
	current := writeSample(t, path, 86500, 3861802)
	reference := runCLI(t, App{}, "--from-file", path, "--since", oldPath)
	if reference.code != 0 || reference.stderr != "" || !strings.Contains(reference.out, "30.7 GB/day") ||
		strings.Count(reference.out, "Daily writes") != 1 || strings.Contains(reference.out, "SYNTHETIC") {
		t.Fatal(reference)
	}
	reads := 0
	live := App{Client: smartctl.Client{Run: func(_ context.Context, args ...string) ([]byte, int, error) {
		reads++
		if strings.Join(args, " ") != "-a -j -d nvme /dev/nvme2" {
			t.Fatal("unexpected smartctl command", args)
		}
		return current, 0, nil
	}}}
	for _, got := range []cliResult{
		runCLI(t, App{In: bytes.NewReader(current)}, "--since", oldPath, "--from-file", "-"),
		runCLI(t, App{In: bytes.NewReader(old)}, "--since=-", "--from-file", path),
		runCLI(t, live, "--since", oldPath, "-d", "nvme", "/dev/nvme2"),
	} {
		if got != reference {
			t.Fatalf("got %+v, want %+v", got, reference)
		}
	}
	if reads != 1 {
		t.Fatal("expected only the current read", reads)
	}

	md := runCLI(t, App{}, "--since", oldPath, "--from-file", path, "--markdown")
	if md.code != 0 || md.stderr != "" || !strings.Contains(md.out, "| Daily writes | 30.7 GB/day | INFO |") {
		t.Fatal(md)
	}

	got := runCLI(t, App{}, "--since", oldPath, "--from-file", path, "--json")
	if got.code != 0 || got.stderr != "" || strings.Contains(got.out, "SYNTHETIC") || strings.Contains(got.out, "time_t") {
		t.Fatal(got)
	}
	dec := json.NewDecoder(strings.NewReader(got.out))
	dec.UseNumber()
	var report output
	if err := dec.Decode(&report); err != nil || len(report.Devices) != 1 {
		t.Fatal(err, report)
	}
	for _, a := range report.Devices[0].Attributes {
		if a.ID == "daily_writes" && a.Value == json.Number("30720000000") && a.Unit == "bytes/day" && a.Status == "INFO" {
			return
		}
	}
	t.Fatal("missing daily writes", got.out)
}

func TestUnavailableDailyWritesPreserveReport(t *testing.T) {
	// The captures have no usable serial or WWN, even when the path matches.
	for _, name := range []string{"nvme", "worn", "realtek", "truncated"} {
		path := "../../testdata/fixtures/" + name + ".json"
		want := runCLI(t, App{}, "--from-file", path, "--json")
		got := runCLI(t, App{}, "--since", path, "--from-file", path, "--json")
		if got.code != want.code || got.out != want.out || !strings.Contains(got.stderr, "Daily writes unavailable") {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestInvalidSinceNeverReadsDevices(t *testing.T) {
	for _, args := range []string{
		"--since=", "--since -", "--since - --from-file -",
		"--since - /dev/a /dev/b", "--since - --summary /dev/a",
		"--since - --warnings-only /dev/a", "--since missing.json /dev/a",
		"--since - --since - /dev/a", "--since - /dev/a",
	} {
		got := runCLI(t, App{In: strings.NewReader("invalid input")}, strings.Fields(args)...)
		if got.code != 4 || got.out != "" || got.stderr == "" {
			t.Errorf("%s: %+v", args, got)
		}
	}
}

func TestMissingCaptureBeforeStdin(t *testing.T) {
	for _, tc := range []struct{ current, previous, want string }{
		{"-", "missing.json", "--since:"},
		{"missing.json", "-", "--from-file:"},
	} {
		in := strings.NewReader("unread")
		got := runCLI(t, App{In: in}, "--from-file", tc.current, "--since", tc.previous)
		if got.code != 4 || !strings.HasPrefix(got.stderr, tc.want) || in.Len() != len("unread") {
			t.Fatal(got)
		}
	}
}
