package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"smarthealth/internal/smartctl"
	"strings"
	"testing"
)

type failedOutput struct{}

func (failedOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestOutputFailure(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/fixtures/nvme.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{"/dev/a", "--summary /dev/a", "--json /dev/a", "--markdown /dev/a", "--version", "--help", "completion --help", "completion bash"} {
		t.Run(args, func(t *testing.T) {
			var stderr strings.Builder
			app := App{Err: &stderr}
			app.Terminal.Out = failedOutput{}
			app.Client.Run = func(context.Context, ...string) ([]byte, int, error) { return raw, 0, nil }
			if code := app.Run(t.Context(), strings.Fields(args)); code != 4 || strings.Count(stderr.String(), io.ErrClosedPipe.Error()) != 1 {
				t.Fatalf("exit %d, stderr %q", code, stderr.String())
			}
		})
	}
}

func TestSummaryDiagnosticCleansDevicePath(t *testing.T) {
	const path = "/dev/disk\nline\x1b[31m"
	var out, stderr strings.Builder
	app := App{Err: &stderr}
	app.Terminal.Out = &out
	app.Client.Run = func(_ context.Context, args ...string) ([]byte, int, error) {
		if got := args[len(args)-1]; got != path {
			t.Fatalf("changed device argument to %q", got)
		}
		return []byte(`{"smartctl":{"exit_status":2}}`), 2, nil
	}
	code := app.Run(t.Context(), []string{"--summary", path})
	if code != 3 || strings.Contains(out.String()+stderr.String(), "\x1b") ||
		strings.Count(stderr.String(), "\n") != 1 || !strings.Contains(stderr.String(), "incomplete diagnostics") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
	}
}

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

func TestConflictingTemperatureFlags(t *testing.T) {
	for _, args := range []string{
		"--celsius --fahrenheit",
		"--fahrenheit --celsius /dev/sda",
		"--from-file - --json --celsius --fahrenheit",
	} {
		in := strings.NewReader("unread")
		got := runCLI(t, App{In: in}, strings.Fields(args)...)
		if got.code != 4 || got.out != "" || in.Len() != len("unread") ||
			!strings.Contains(got.stderr, "--celsius") || !strings.Contains(got.stderr, "--fahrenheit") {
			t.Errorf("%s: %+v", args, got)
		}
	}
}

func TestTemperatureLocale(t *testing.T) {
	for _, tc := range []struct {
		all, measurement, lang, want string
	}{
		{"", "", "", "37°C"},
		{"", "", "en_US.UTF-8", "99°F"},
		{"", "", "es_US", "99°F"},
		{"", "", "chr_US.UTF-8", "99°F"},
		{"", "", "en-us", "99°F"},
		{"", "", "en_GB.UTF-8", "37°C"},
		{"", "en_US@modifier", "it_IT", "99°F"},
		{"", "it_IT.UTF-8", "en_US", "37°C"},
		{"es_US.UTF-8@modifier", "it_IT", "en_GB", "99°F"},
		{"C", "en_US", "en_US", "37°C"},
		{"C.UTF-8", "en_US", "en_US", "37°C"},
		{"POSIX", "en_US", "en_US", "37°C"},
		{"unknown", "en_US", "en_US", "37°C"},
		{"", "en_USA", "en_US", "37°C"},
		{"", "", "en_GB.UTF-8@en_US", "37°C"},
		{"", "", "_US", "37°C"},
		{"", "", "12_US", "37°C"},
	} {
		t.Setenv("LC_ALL", tc.all)
		t.Setenv("LC_MEASUREMENT", tc.measurement)
		t.Setenv("LANG", tc.lang)
		got := runCLI(t, App{}, "--summary", "--from-file", "../../testdata/fixtures/nvme.json")
		if got.code != 0 || got.stderr != "" || !strings.Contains(got.out, tc.want) {
			t.Errorf("%+v: %+v", tc, got)
		}
	}
}

func TestTemperatureFlags(t *testing.T) {
	for _, tc := range []struct {
		current, flag, want string
		code                int
	}{
		{"51", "--summary", "124°F", 0},
		{"54", "--warnings-only", "At or above device warning limit (129°F)", 1},
		{"62", "--all", "At or above device critical limit (144°F)", 2},
		{"null", "--no-color", "No valid current reading", 3},
	} {
		t.Run(tc.flag, func(t *testing.T) {
			raw := fmt.Appendf(nil, `{"device":{"protocol":"ATA"},"rotation_rate":0,"smart_status":{"passed":true},
				"temperature":{"current":%s,"op_limit_max":54,"critical_limit_max":62},
				"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","raw":{"value":0}}]}}`, tc.current)
			run := func(flags ...string) string {
				t.Helper()
				var out, stderr strings.Builder
				app := App{Err: &stderr}
				app.Terminal.Out = &out
				app.Client.Run = func(context.Context, ...string) ([]byte, int, error) { return raw, 0, nil }
				if code := app.Run(t.Context(), append(flags, "/dev/a")); code != tc.code || stderr.Len() != 0 {
					t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
				}
				return out.String()
			}
			t.Setenv("LC_ALL", "it_IT.UTF-8")
			wantJSON := run("--json")
			celsius := run(tc.flag)
			if strings.Contains(celsius, "°F") || tc.current != "null" && !strings.Contains(celsius, tc.current+"°C") {
				t.Fatal(celsius)
			}
			fahrenheit := run("--fahrenheit", tc.flag)
			if !strings.Contains(fahrenheit, tc.want) || strings.Contains(fahrenheit, "°C") || tc.current == "null" && strings.Contains(fahrenheit, "°F") {
				t.Fatal(fahrenheit)
			}

			t.Setenv("LC_ALL", "en_US.UTF-8")
			if run(tc.flag) != fahrenheit {
				t.Error("US locale differs from explicit Fahrenheit")
			}
			if run("--celsius", tc.flag) != celsius {
				t.Error("--celsius did not override the US locale")
			}
			if run("--json") != wantJSON || run("--json", "--fahrenheit") != wantJSON || run("--json", "--celsius") != wantJSON {
				t.Error("locale or temperature flag changed the JSON report")
			}
		})
	}
}

func TestATAStatisticsByOutputMode(t *testing.T) {
	const primary = `{"device":{"protocol":"ATA"},"logical_block_size":512,
		"rotation_rate":0,"smart_status":{"passed":true},"temperature":{"current":32},
		"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","raw":{"value":3}}]}}`
	const extra = `{"ata_device_statistics":{"pages":[{"number":1,"table":[
		{"offset":40,"value":10,"flags":{"valid":true}}]}]}}`
	for _, tc := range []struct {
		options   string
		wantStats int
	}{
		{"", 1}, {"--all", 1}, {"--json", 1},
		{"--markdown", 1}, {"--markdown --summary", 0}, {"--markdown -w", 0},
		{"--summary", 0}, {"--warnings-only", 0}, {"--json -w", 0},
	} {
		t.Run(tc.options, func(t *testing.T) {
			var out, stderr strings.Builder
			app := App{Err: &stderr}
			app.Terminal.Out = &out
			reads, stats := 0, 0
			app.Client.Run = func(_ context.Context, args ...string) ([]byte, int, error) {
				switch strings.Join(args, " ") {
				case "-a -j -d sat /dev/sda":
					reads++
					return []byte(primary), 0, nil
				case "-l devstat,1 -j -d sat /dev/sda":
					stats++
					return []byte(extra), 0, nil
				default:
					t.Fatalf("unexpected command %v", args)
					return nil, 0, nil
				}
			}
			code := app.Run(t.Context(), append(strings.Fields(tc.options), "-d", "sat", "/dev/sda"))
			if code != 1 || stderr.Len() != 0 || !strings.Contains(out.String(), "WARNING") {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
			}
			if reads != 1 || stats != tc.wantStats || strings.Contains(out.String(), "Data read") != (tc.wantStats == 1) {
				t.Fatalf("primary reads %d, statistics reads %d, output %q", reads, stats, out.String())
			}
		})
	}
}

func TestCanceledBetweenDevices(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/fixtures/870-qvo.json")
	if err != nil {
		t.Fatal(err)
	}
	for status, want := range map[int]int{0: 3, 8: 2} {
		ctx, cancel := context.WithCancel(t.Context())
		var out, stderr strings.Builder
		app := App{Err: &stderr}
		app.Terminal.Out = &out
		app.Client.Run = func(_ context.Context, args ...string) ([]byte, int, error) {
			if args[len(args)-1] != "/dev/a" {
				t.Fatal("started another device after cancellation", args)
			}
			if args[0] == "-l" {
				cancel()
				return nil, 0, ctx.Err()
			}
			return raw, status, nil
		}
		code := app.Run(ctx, []string{"--json", "/dev/a", "/dev/b"})
		cancel()
		var got output
		if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
			t.Fatal(err)
		}
		if code != want || stderr.Len() != 0 || !strings.Contains(got.ScanError, "canceled") ||
			len(got.Devices) != 1 || got.Devices[0].Diagnostics != "COMPLETE" {
			t.Fatalf("exit %d, scan error %q, devices %+v", code, got.ScanError, got.Devices)
		}
	}
}
