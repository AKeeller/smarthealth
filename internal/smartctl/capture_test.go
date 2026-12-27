package smartctl

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCaptureMatchesLiveRead(t *testing.T) {
	const raw = `{
		"device":{"name":"/dev/test","protocol":"NVMe","type":"sntrealtek"},
		"smartctl":{"exit_status":10,"messages":[{"string":"Private data: permission denied"}]},
		"smart_status":{"passed":false},
		"nvme_smart_health_information_log":{"data_units_written":18446744073709551616}
	}`
	c := Client{Timeout: time.Second, Run: func(context.Context, ...string) ([]byte, int, error) {
		return []byte(raw), 0, nil
	}}
	live := c.Read(t.Context(), Device{"/dev/test", "sntrealtek"})
	saved, err := ParseCapture(strings.NewReader(raw))
	if err != nil || !reflect.DeepEqual(saved, live) {
		t.Fatal(err, saved, live)
	}
	if saved.Exit != 10 || saved.Err == nil || !strings.Contains(saved.Err.Error(), "permission denied") ||
		strings.Contains(saved.Err.Error(), "Private") {
		t.Fatal(saved.Err, saved.Exit)
	}
	if n := saved.Data.Child("nvme_smart_health_information_log")["data_units_written"]; n != json.Number("18446744073709551616") {
		t.Fatal("lost counter precision", n)
	}
}

func TestRecordedCommandFailures(t *testing.T) {
	for raw, hint := range map[string]string{
		`{"smartctl":{"exit_status":1}}`: "rejected options",
		`{"smartctl":{"exit_status":2}}`: "cannot open device",
	} {
		saved, err := ParseCapture(strings.NewReader(raw))
		if err != nil || saved.Err == nil || !strings.Contains(saved.Err.Error(), hint) {
			t.Errorf("%s: %v, %v", raw, saved, err)
		}
	}
}

func TestCaptureWithoutDeviceName(t *testing.T) {
	for _, raw := range []string{
		`{"smart_support":{"available":false}}`,
		`{"smart_support":false}`,
		`{"smartctl":{"exit_status":2}}`,
		`{"temperature":{"current":0}}`,
		`{"power_on_time":{"hours":0}}`,
		`{"power_cycle_count":0}`,
		`{"scsi_grown_defect_list":0}`,
		`{"device":"bad label","smart_status":{"passed":false}}`,
		`{"device":{"name":" ","info_name":"private"}}`,
	} {
		saved, err := ParseCapture(strings.NewReader(raw))
		if err != nil || saved.Device.Path != "offline" {
			t.Errorf("%s: %v, %v", raw, saved, err)
		}
	}
}

func TestInvalidCapture(t *testing.T) {
	for raw, hint := range map[string]string{
		"": "invalid", "null": "invalid", "[]": "invalid", "{}": "invalid",
		`{"temperature":{}`: "invalid",
		`{"device":{}} {}`:  "invalid",
		`{"other":true}`:    "smartctl -a -j",
		`{"device":"/dev/sda","health":"GOOD","attributes":[]}`: "smartctl -a -j",
		`{"temperature":"hot"}`:                                 "smartctl -a -j",
		`{"model_name":123,"smart_status":true}`:                "smartctl -a -j",
		`{"devices":[],"smartctl":{"exit_status":2}}`:           "scan",
		`{"schema_version":1,"devices":[]}`:                     "smarthealth",
	} {
		if _, err := ParseCapture(strings.NewReader(raw)); err == nil || !strings.Contains(err.Error(), hint) {
			t.Errorf("%q: got %v, want %q", raw, err, hint)
		}
	}
}
