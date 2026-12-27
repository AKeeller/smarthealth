package smartctl

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadCombinesProcessAndJSONExitBits(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	// A wrapper reports an access failure while forwarding a failing SMART
	// assessment. Keep the assessment and both bits without echoing raw messages.
	const script = `#!/bin/sh
echo '{"smartctl":{"exit_status":8,"messages":[{"string":"Private device: Permission denied"}]},"smart_status":{"passed":false}}'
exit 2
`
	if err := os.WriteFile(filepath.Join(dir, "smartctl"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	c := Client{Timeout: time.Second, Run: Execute}
	r := c.Read(t.Context(), Device{Path: "/dev/a"})
	if r.Exit != 10 || r.Data.Child("smart_status")["passed"] != false ||
		r.Err == nil || !strings.Contains(r.Err.Error(), "permission denied") || strings.Contains(r.Err.Error(), "Private") {
		t.Fatal(r)
	}
}

func TestScanRead(t *testing.T) {
	c := Client{Timeout: time.Second, Run: func(_ context.Context, a ...string) ([]byte, int, error) {
		switch strings.Join(a, " ") {
		case "--scan-open -j":
			return []byte(`{"devices":[{"name":"/dev/sda","type":"sntrealtek"},{"name":"/dev/sdb","type":"sat"}]}`), 0, nil
		case "-a -j -d sntrealtek /dev/sda", "-a -j -d sat /dev/sdb":
			return []byte(`{"smart_status":{"passed":false}}`), 72, nil
		default:
			t.Fatal(a)
			return nil, 0, nil
		}
	}}
	ds, err := c.Scan(t.Context())
	if err != nil || len(ds) != 2 {
		t.Fatal(ds, err)
	}
	for _, d := range ds {
		r := c.Read(t.Context(), d)
		if r.Exit != 72 || r.Err != nil || r.Data == nil {
			t.Fatal(r)
		}
	}
}

func TestScanKeepsDevicesAroundInvalidEntries(t *testing.T) {
	for _, invalid := range []string{`null`, `"not an object"`, `{"name":"bad-path"}`} {
		c := Client{Timeout: time.Second, Run: func(context.Context, ...string) ([]byte, int, error) {
			return []byte(`{"devices":[{"name":"/dev/a"},` + invalid + `,{"name":"/dev/b","type":"sat"}]}`), 0, nil
		}}
		devices, err := c.Scan(t.Context())
		if err == nil || len(devices) != 2 || devices[0].Path != "/dev/a" || devices[1] != (Device{"/dev/b", "sat"}) {
			t.Errorf("entry %s: devices %v, error %v", invalid, devices, err)
		}
	}
}

func TestErrors(t *testing.T) {
	for _, raw := range []string{"", "null", "[]", "{}", "{", "{}{}"} {
		if _, err := Decode([]byte(raw)); err == nil {
			t.Error(raw)
		}
	}
	c := Client{Timeout: time.Second, Run: func(context.Context, ...string) ([]byte, int, error) { return []byte(`{"devices":[]}`), 0, nil }}
	if _, err := c.Scan(t.Context()); err == nil {
		t.Fatal("empty scan")
	}
	c.Run = func(ctx context.Context, _ ...string) ([]byte, int, error) { <-ctx.Done(); return nil, 0, nil }
	c.Timeout = time.Millisecond
	if _, err := c.Scan(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestOptionalStatistics(t *testing.T) {
	for _, code := range []int{0, 4} {
		calls := 0
		c := Client{Timeout: time.Second, Run: func(_ context.Context, args ...string) ([]byte, int, error) {
			calls++
			switch strings.Join(args, " ") {
			case "-a -j -d sat /dev/sda":
				return []byte(`{"device":{"protocol":"ATA"},"logical_block_size":512}`), 64, nil
			case "-l devstat,1 -j -d sat /dev/sda":
				return []byte(`{"ata_device_statistics":{"pages":[]}}`), code, nil
			default:
				t.Fatal(args)
				return nil, 0, nil
			}
		}}
		r := c.Read(t.Context(), Device{"/dev/sda", "sat"})
		if calls != 2 || r.Exit != 64 || r.Err != nil || (r.Data["ata_device_statistics"] != nil) != (code == 0) {
			t.Fatal(calls, r)
		}
	}
}
