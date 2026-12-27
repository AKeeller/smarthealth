package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"smarthealth/internal/smartctl"
)

type cliResult struct {
	code        int
	out, stderr string
}

func runCLI(t *testing.T, app App, args ...string) cliResult {
	t.Helper()
	var out, stderr strings.Builder
	app.Terminal.Out, app.Err = &out, &stderr
	if app.Client.Run == nil {
		app.Client.Run = func(_ context.Context, args ...string) ([]byte, int, error) {
			t.Fatalf("unexpected smartctl invocation %v", args)
			return nil, 0, nil
		}
	}
	code := app.Run(t.Context(), args)
	return cliResult{code, out.String(), stderr.String()}
}

func TestOfflineMatchesLiveReport(t *testing.T) {
	for _, name := range []string{"hdd", "nvme", "sas", "crc", "rtl9210b", "usb-sata"} {
		t.Run(name, func(t *testing.T) {
			path := "../../testdata/fixtures/" + name + ".json"
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			data, err := smartctl.Decode(raw)
			if err != nil {
				t.Fatal(err)
			}
			dev := data.Child("device")
			live := App{Client: smartctl.Client{Run: func(context.Context, ...string) ([]byte, int, error) {
				return raw, 0, nil
			}}}
			for _, flags := range []string{
				"", "--summary", "--all --fahrenheit", "--warnings-only", "--json", "--json -w",
				"--markdown", "--markdown --summary", "--markdown --all --celsius", "--markdown -w",
			} {
				options := strings.Fields(flags)
				want := runCLI(t, live, append(options, "-d", dev.Text("type"), dev.Text("name"))...)
				file := runCLI(t, App{}, append([]string{"--from-file", path}, options...)...)
				stdin := runCLI(t, App{In: bytes.NewReader(raw)}, append(options, "--from-file=-")...)
				if want.code == 4 || want.out == "" || file != want || stdin != want {
					t.Errorf("%s\nlive %+v\nfile %+v\nstdin %+v", flags, want, file, stdin)
				}
			}
		})
	}
}

func TestOfflinePartialAndPrivate(t *testing.T) {
	const raw = `{
		"serial_number":"private identifier","wwn":{"id":"private id"},
		"smartctl":{"exit_status":10,"argv":["private arguments"],"messages":[{"string":"private: Permission denied"}]},
		"device":{"name":"/dev/test\n\u001b[31m","protocol":"ATA"},
		"temperature":{"current":65}
	}`
	for _, flag := range []string{"--summary", "--json", "--all"} {
		got := runCLI(t, App{In: strings.NewReader(raw)}, "--from-file", "-", flag)
		if got.code != 2 || !strings.Contains(got.out, "CRITICAL") || strings.Contains(got.out+got.stderr, "private") ||
			strings.Contains(got.out+got.stderr, "\x1b") {
			t.Fatal(flag, got)
		}
		switch flag {
		case "--summary":
			if strings.Count(got.stderr, "\n") != 1 || !strings.Contains(got.stderr, "incomplete diagnostics") {
				t.Fatal(got)
			}
		case "--json":
			var o output
			if json.Unmarshal([]byte(got.out), &o) != nil || len(o.Devices) != 1 || o.Devices[0].Exit != 10 ||
				o.Devices[0].Diagnostics != "PARTIAL" || !strings.Contains(got.out, "permission denied") {
				t.Fatal(got)
			}
		}
	}
}

func TestOfflineNoOptionalQuery(t *testing.T) {
	got := runCLI(t, App{}, "--from-file", "../../testdata/fixtures/870-qvo.json")
	if got.code != 0 || !strings.Contains(got.out, "offline") || !strings.Contains(got.out, "202.3 TB") {
		t.Fatal(got)
	}
	got = runCLI(t, App{}, "--from-file", "../../testdata/fixtures/unsupported.json")
	if got.code != 3 || !strings.Contains(got.out, "UNKNOWN") {
		t.Fatal(got)
	}
}

func TestOfflineNVMeSensors(t *testing.T) {
	run := func(flags ...string) string {
		t.Helper()
		got := runCLI(t, App{}, append([]string{"--from-file", "../../testdata/fixtures/rtl9210b.json"}, flags...)...)
		if got.code != 0 || got.stderr != "" {
			t.Fatal(got)
		}
		return got.out
	}
	if text := run("--all", "--fahrenheit"); !strings.Contains(text, "100°F") ||
		!strings.Contains(text, "120°F") || strings.Contains(text, "°C") {
		t.Fatal(text)
	}
	for _, text := range []string{run(), run("--summary"), run("--warnings-only"), run("--json", "-w")} {
		if strings.Contains(text, "Temperature sensor") || strings.Contains(text, "temperature_sensor_") {
			t.Fatal(text)
		}
	}
	var report output
	if err := json.Unmarshal([]byte(run("--json", "--fahrenheit")), &report); err != nil {
		t.Fatal(err)
	}
	for _, a := range report.Devices[0].Attributes {
		if a.ID == "temperature_sensor_1" && a.Value == float64(49) && a.Unit == "°C" && a.Status == "INFO" {
			return
		}
	}
	t.Fatal("missing Celsius sensor", report)
}

func TestInvalidOfflineInputNeverScans(t *testing.T) {
	for _, tc := range []struct{ args, data, hint string }{
		{"--from-file", "", "argument"},
		{"--from-file=", "", "capture file"},
		{"--from-file - --from-file -", "", "capture file"},
		{"--from-file - /dev/sda", "", "without device"},
		{"-d sat --from-file -", "", "without device"},
		{"--from-file - -d=", "", "without device"},
		{"--device-type= --from-file -", "", "without device"},
		{"--from-file - --summary --json", "", "separately"},
		{"--from-file missing.json", "", "--from-file"},
		{"--from-file .", "", "regular file"},
		{"--from-file /dev/null", "", "regular file"},
		{"--from-file -", "", "invalid"},
		{"--from-file -", `{"smart_status":`, "invalid"},
		{"--from-file -", `{"devices":[]}`, "scan"},
		{"--from-file -", `{"schema_version":1,"devices":[]}`, "smarthealth report"},
	} {
		got := runCLI(t, App{In: strings.NewReader(tc.data)}, strings.Fields(tc.args)...)
		if got.code != 4 || got.out != "" || !strings.Contains(got.stderr, tc.hint) {
			t.Errorf("%s: %+v", tc.args, got)
		}
	}
}

func TestUnavailableCaptureInput(t *testing.T) {
	got := runCLI(t, App{}, "--from-file", "-")
	if got.code != 4 || got.out != "" || !strings.Contains(got.stderr, "standard input unavailable") {
		t.Fatal(got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (App{}).readCapture(ctx, "-"); err != context.Canceled {
		t.Fatal("canceled command attempted input", err)
	}
}

func TestInterruptWhileReadingStdin(t *testing.T) {
	in, writer := io.Pipe()
	defer in.Close()
	defer writer.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var out strings.Builder
	app := App{In: in, Err: io.Discard}
	app.Terminal.Out = &out
	done := make(chan int, 1)
	go func() { done <- app.Run(ctx, []string{"--from-file", "-", "--json"}) }()
	// Wait for the first read before canceling, keeping the pipe open.
	go func() {
		if _, err := io.WriteString(writer, "{"); err == nil {
			cancel()
		}
	}()
	select {
	case code := <-done:
		if code != 3 || !strings.Contains(out.String(), "context canceled") || !strings.Contains(out.String(), `"devices": []`) {
			t.Fatal(code, out.String())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled command still waiting for EOF")
	}
}

func TestPowerCyclesVisibility(t *testing.T) {
	for _, tc := range []struct {
		name, raw, want string
	}{
		{"zero", `{"device":{"protocol":"ATA"},"power_cycle_count":0}`, "Power cycles 0 INFO"},
		{"missing", `{"device":{"protocol":"ATA"}}`, ""},
		{"nvme", `{"nvme_smart_health_information_log":{"power_cycles":1234}}`, "Power cycles 1,234 INFO"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, flag := range []string{"", "--all", "--summary", "--warnings-only"} {
				app := App{In: strings.NewReader(tc.raw)}
				got := runCLI(t, app, append([]string{"--from-file", "-"}, strings.Fields(flag)...)...)
				out := strings.Join(strings.Fields(got.out), " ")
				if got.code == 4 || out == "" {
					t.Fatal(flag, got)
				}
				if tc.want == "" || flag == "--summary" || flag == "--warnings-only" {
					if strings.Contains(out, "Power cycles") {
						t.Errorf("%s unexpected power cycles in %s", flag, out)
					}
				} else if strings.Count(out, "Power cycles") != 1 || !strings.Contains(out, tc.want) {
					t.Errorf("%s expected %q once in %s", flag, tc.want, out)
				}
			}
		})
	}
}

func TestATAPowerRowOrder(t *testing.T) {
	// The drive supplies cycles in the ATA table and hours at the top level.
	const raw = `{
		"rotation_rate":0, "power_on_time":{"hours":120},
		"ata_smart_attributes":{"table":[
			{"id":12,"name":"Power_Cycle_Count","raw":{"value":7}},
			{"id":241,"name":"Total_LBAs_Written","raw":{"value":987}}
		]}
	}`
	for _, flag := range []string{"", "--all", "--markdown", "--markdown --all"} {
		args := append([]string{"--from-file", "-"}, strings.Fields(flag)...)
		got := runCLI(t, App{In: strings.NewReader(raw)}, args...)
		rows := strings.Join(strings.Fields(strings.ReplaceAll(got.out, "|", " ")), " ")
		for _, want := range []string{"Total LBAs Written 987 INFO", "Power-on hours 120 h INFO", "Power cycles 7 INFO"} {
			var found bool
			_, rows, found = strings.Cut(rows, want)
			if !found {
				t.Fatalf("%s missing or misplaced %q\n%s", flag, want, got.out)
			}
		}
	}
}
