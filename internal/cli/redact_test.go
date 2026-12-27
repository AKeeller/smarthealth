package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRedactReports(t *testing.T) {
	// Keep the identity available to model-specific ATA assessment, then
	// remove it in every format, including the incomplete summary notice.
	app := App{}
	app.Client.Run = func(_ context.Context, args ...string) ([]byte, int, error) {
		switch strings.Join(args, " ") {
		case "--scan-open -j":
			return []byte(`{"devices":[{"name":"/dev/private-a","type":"sat"},{"name":"/dev/private-b"}]}`), 0, nil
		case "-a -j -d sat /dev/private-a":
			raw, err := os.ReadFile("../../testdata/fixtures/870-qvo.json")
			return raw, 0, err
		case "-l devstat,1 -j -d sat /dev/private-a":
			return nil, 4, nil
		case "-a -j /dev/private-b":
			return []byte(`{"device":{"protocol":"SCSI"},"scsi_model_name":"Private Model","smart_status":{"passed":false}}`), 8, nil
		default:
			t.Fatal("unexpected command", args)
			return nil, 0, nil
		}
	}
	for _, mode := range []string{
		"", "--all", "--warnings-only", "--summary", "--markdown", "--markdown --summary", "--markdown --all", "--json", "--json -w",
	} {
		t.Run(mode, func(t *testing.T) {
			flags := strings.Fields(mode)
			before := runCLI(t, app, flags...)
			got := runCLI(t, app, append(flags, "--redact")...)
			if before.code != 2 || got.code != before.code || !strings.Contains(before.out, "/dev/private") ||
				!strings.Contains(got.out, "Disk 1") || !strings.Contains(got.out, "Disk 2") || !strings.Contains(got.out, "CRITICAL") {
				t.Fatal(got)
			}
			for _, secret := range []string{"/dev/", "private", "Samsung", "870 QVO"} {
				if strings.Contains(strings.ToLower(got.out+got.stderr), strings.ToLower(secret)) {
					t.Fatalf("leaked %q in %+v", secret, got)
				}
			}
			if strings.Contains(mode, "--summary") && !strings.Contains(got.stderr, "Disk 2 has incomplete diagnostics") {
				t.Fatal(got)
			}
			if strings.Contains(mode, "--summary") || strings.Contains(mode, "--markdown") {
				if strings.Contains(strings.ToLower(got.out), "model") {
					t.Fatal("empty model column", got.out)
				}
			}
			if (mode == "" || mode == "--markdown") && !strings.Contains(got.out, "202.3 TB") {
				t.Fatal("lost model-specific write total", got)
			}
			if strings.Contains(mode, "--json") {
				var want, actual output
				if json.Unmarshal([]byte(before.out), &want) != nil || json.Unmarshal([]byte(got.out), &actual) != nil ||
					len(want.Devices) != 2 || strings.Contains(got.out, `"model":`) {
					t.Fatal(got)
				}
				want.Devices[0].Device, want.Devices[1].Device = "Disk 1", "Disk 2"
				want.Devices[0].Model, want.Devices[1].Model = "", ""
				if !reflect.DeepEqual(want, actual) {
					t.Fatal("redaction changed report data", got)
				}
			}
		})
	}
}

func TestRedactVendorLabels(t *testing.T) {
	const raw = `{
		"device":{"name":"private_label","protocol":"ATA"},
		"model_name":"private_model",
		"ata_smart_attributes":{"table":[
			{"id":179,"name":"private_model_writes","raw":{"value":15}},
			{"id":180,"name":"private_label_events","raw":{"value":2}}
		]}
	}`
	got := runCLI(t, App{In: strings.NewReader(raw)}, "--redact", "--json", "--from-file", "-")
	if got.code != 3 || !strings.Contains(got.out, "ata_179") || strings.Contains(got.out, "private") {
		t.Fatal(got)
	}
}

func TestRedactMissingIdentityKeepsFindings(t *testing.T) {
	got := runCLI(t, App{}, "--redact", "--markdown", "--from-file", "../../testdata/fixtures/failing.json")
	if got.code != 2 || !strings.Contains(got.out, "| Offline uncorrectable | 8 | CRITICAL |") {
		t.Fatal(got)
	}
}

func TestRedactShortLabelKeepsDiagnostics(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/fixtures/failing.json")
	if err != nil {
		t.Fatal(err)
	}
	// A short label should not match individual letters inside ATA or
	// "Reallocated sectors".
	withLabel := strings.Replace(string(raw), `"protocol"`, `"name":"A","protocol"`, 1)
	got := runCLI(t, App{In: strings.NewReader(withLabel)}, "--from-file", "-", "--redact", "--json")
	if got.code != 2 || !strings.Contains(got.out, `"protocol": "ATA"`) ||
		!strings.Contains(got.out, "Reallocated sectors") || !strings.Contains(got.out, "Offline uncorrectable") {
		t.Fatal(got)
	}
}

func TestRedactOfflineComparison(t *testing.T) {
	dir := t.TempDir()
	previous := filepath.Join(dir, "previous.json")
	writeSample(t, previous, 100, 3801802)
	raw := writeSample(t, filepath.Join(dir, "current.json"), 86500, 3861802)
	for _, format := range []string{"--markdown", "--json", "--no-color"} {
		got := runCLI(t, App{In: strings.NewReader(string(raw))}, "--redact", "--since", previous, "--from-file", "-", format)
		if got.code != 0 || got.stderr != "" || !strings.Contains(got.out, "Disk 1") ||
			!strings.Contains(got.out, "Daily writes") || strings.Contains(got.out, "TOSHIBA") ||
			strings.Contains(got.out, "/dev/") || strings.Contains(got.out, "SYNTHETIC") {
			t.Error(format, got)
		}
	}
}

func TestRedactDiagnosticText(t *testing.T) {
	const raw = `{
		"device":{"name":"/dev/private-drive","protocol":"NVMe"},
		"model_name":"Private Model",
		"nvme_self_test_log":{"table":[{
			"self_test_code":{"string":"PRIVATE-MODEL"},
			"self_test_result":{"value":0,"string":"test on /dev/private-drive"}
		}]}
	}`
	app := App{}
	app.Client.Run = func(_ context.Context, args ...string) ([]byte, int, error) {
		return nil, 0, errors.New("cannot access /dev/private-drive")
	}
	for _, mode := range []string{"--no-color", "--json", "--markdown"} {
		for _, got := range []cliResult{
			runCLI(t, App{In: strings.NewReader(raw)}, "--redact", "--from-file", "-", mode, "--all"),
			runCLI(t, app, "--redact", mode),
			runCLI(t, app, "--redact", mode, "/dev/private-drive"),
		} {
			if got.code != 3 || got.out+got.stderr == "" || strings.Contains(strings.ToLower(got.out+got.stderr), "private") {
				t.Errorf("%s: %+v", mode, got)
			}
		}
	}
}

func TestRedactInputErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private capture.json")
	for _, args := range [][]string{
		{"--redact", "--from-file", path},
		{"--since", path, "--redact", "/dev/sda"},
		{"--redact", "--from-file", "-", "--from-file", path},
	} {
		got := runCLI(t, App{}, args...)
		if got.code != 4 || got.out != "" || got.stderr == "" || strings.Contains(got.stderr, "private") {
			t.Errorf("%v: %+v", args, got)
		}
	}
}
