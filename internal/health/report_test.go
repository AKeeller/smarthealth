package health

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"smarthealth/internal/smartctl"
)

func TestWear(t *testing.T) {
	for _, tc := range []struct {
		n              int64
		status, health string
	}{
		{0, Good, Good}, {49, Good, Good}, {50, Warning, Good}, {79, Warning, Good}, {80, Warning, Warning}, {99, Warning, Warning}, {100, Critical, Critical}, {101, Critical, Critical}, {255, Critical, Critical},
	} {
		r := Report{Health: Good}
		r.wear(tc.n, DefaultPolicy())
		if r.Health != tc.health || r.Attributes[0].Status != tc.status || *r.Remaining != max(0, 100-tc.n) {
			t.Error(tc, r)
		}
	}
}

func fixtureBytes(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../testdata/fixtures/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fixture(t testing.TB, name string) smartctl.Object {
	t.Helper()
	o, err := smartctl.Decode(fixtureBytes(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func BenchmarkAnalyze(b *testing.B) {
	for _, name := range []string{"hdd", "nvme", "sas", "usb-sata"} {
		b.Run(name, func(b *testing.B) {
			in := smartctl.Result{Data: fixture(b, name)}
			policy := DefaultPolicy()
			b.ReportAllocs()
			for b.Loop() {
				Analyze(in, policy)
			}
		})
	}
}

func TestLogProtocolFallback(t *testing.T) {
	for name, protocol := range map[string]string{"hdd": "ATA", "nvme": "NVMe", "sas": "SCSI"} {
		o := fixture(t, name)
		delete(o.Child("device"), "protocol")
		r := Analyze(smartctl.Result{Data: o}, DefaultPolicy())
		if r.Protocol != protocol || r.Code() != 0 {
			t.Errorf("%s: %+v", name, r)
		}
	}
	o := fixture(t, "hdd")
	o["nvme_smart_health_information_log"] = map[string]any{}
	if r := Analyze(smartctl.Result{Data: o}, DefaultPolicy()); r.Protocol != "ATA" || r.Code() != 0 {
		t.Fatal("ignored explicit protocol", r)
	}
}

func TestNVMe(t *testing.T) {
	o := fixture(t, "nvme")
	r := Report{Health: Good}
	if !r.nvme(o, DefaultPolicy()) || r.Health != Good || *r.Remaining != 99 {
		t.Fatal(r)
	}
	for _, a := range r.Attributes {
		if a.ID == "data_units_read" && fmt.Sprint(a.Value) == "8086917120000" {
			return
		}
	}
	t.Fatal(r.Attributes)
}
func TestRecordedDisks(t *testing.T) {
	for _, name := range []string{"ssd", "hdd", "crc", "sas"} {
		o := fixture(t, name)
		r := Report{Health: Good}
		if name == "sas" {
			if !r.scsi(o) {
				t.Fatal(r)
			}
		} else if !r.ata(o, DefaultPolicy()) {
			t.Fatal(r)
		}
		if r.Health != Good || name == "crc" && len(r.Recommendations) == 0 {
			t.Error(name, r)
		}
	}
}
func TestAnalyze(t *testing.T) {
	for name, want := range map[string]int{"hdd": 0, "ssd": 0, "nvme": 0, "sas": 0, "crc": 0, "failing": 2, "realtek": 2, "worn": 1, "vendor": 3, "unsupported": 3, "truncated": 3} {
		o := fixture(t, name)
		r := Analyze(smartctl.Result{Data: o}, DefaultPolicy())
		if r.Code() != want {
			t.Error(name, r)
		}
		if name == "realtek" {
			if r.Recommendations[0] != backup || r.Attributes[len(r.Attributes)-2].Value != "Aborted" || r.Attributes[len(r.Attributes)-1].Value != "Short" {
				t.Error(r)
			}
		}
	}
}
func TestExitBits(t *testing.T) {
	for exit, want := range map[int]int{4: 3, 8: 2, 16: 2, 32: 0, 64: 0, 128: 0, 124: 2} {
		r := Analyze(smartctl.Result{Data: fixture(t, "hdd"), Exit: exit}, DefaultPolicy())
		if r.Code() != want {
			t.Error(exit, r)
		}
	}
}
func FuzzSnapshot(f *testing.F) {
	f.Add([]byte(`{"smart_status":{"passed":true}}`))
	f.Add([]byte(`{"smartctl":{"exit_status":10},"temperature":{"current":0}}`))
	f.Add([]byte(`{"nvme_smart_health_information_log":{"temperature_sensors":[null,0,49]}}`))
	for _, name := range []string{"nvme", "realtek", "usb-sata", "worn", "sas"} {
		f.Add(fixtureBytes(f, name))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		input, err := smartctl.ParseCapture(bytes.NewReader(b))
		if err != nil {
			return
		}
		r := Analyze(input, DefaultPolicy())
		if r.Code() == 0 && (r.Passed == nil || !*r.Passed || r.Temperature == nil || r.Diagnostics != Complete) {
			t.Fatal("successful exit without complete diagnostics")
		}
		if r.Passed != nil && !*r.Passed && r.Code() != 2 {
			t.Fatal("manufacturer failure lost")
		}
		if input.Exit&(8|16) != 0 && r.Code() != 2 {
			t.Fatal("recorded failure bit lost", input.Exit)
		}
		if r.Remaining != nil && (*r.Remaining < 0 || *r.Remaining > 100) {
			t.Fatal("invalid endurance estimate", *r.Remaining)
		}
	})
}

func get(t *testing.T, r Report, id string) Attribute {
	t.Helper()
	for _, a := range r.Attributes {
		if a.ID == id {
			return a
		}
	}
	t.Fatal("missing", id)
	return Attribute{}
}

func TestThermalLimits(t *testing.T) {
	for temp, want := range map[int]string{60: Good, 61: Warning, 78: Warning, 79: Critical} {
		o, err := smartctl.Decode(fmt.Appendf(nil, `{"temperature":{"current":%d},"nvme_composite_temperature_threshold":{"warning":61,"critical":79}}`, temp))
		if err != nil {
			t.Fatal(err)
		}
		r := Report{Protocol: "NVMe", Health: Good}
		r.thermal(o, DefaultPolicy())
		if r.Health != want {
			t.Error(temp, r)
		}
	}
}

func TestSAT(t *testing.T) {
	r := Analyze(smartctl.Result{Data: fixture(t, "usb-sata"), Exit: 64}, DefaultPolicy())
	if r.Health != Good || get(t, r, "ata_199").Status != Warning || get(t, r, "last_attempt").Value != "Aborted" || !strings.Contains(get(t, r, "last_success").Interpretation, "100 h") {
		t.Fatal(r)
	}
}

func TestWarningBits(t *testing.T) {
	r := Report{}
	r.criticalBits(255)
	for _, s := range []string{"spare", "Temperature", "Reliability", "read-only", "backup", "Persistent", "bit 6", "bit 7"} {
		if !strings.Contains(r.Attributes[0].Interpretation, s) || r.Health != Critical {
			t.Fatal(s, r)
		}
	}
}

func TestNVMeLimits(t *testing.T) {
	for _, tc := range []struct {
		spare  string
		errors string
		want   string
	}{{"9", "0", Critical}, {"10", "0", Good}, {"10", "1", Warning}, {"101", "0", Unknown}} {
		o := fixture(t, "nvme")
		l := o.Child("nvme_smart_health_information_log")
		l["available_spare"] = json.Number(tc.spare)
		l["media_errors"] = json.Number(tc.errors)
		l["data_units_written"] = json.Number("18446744073709551616")
		r := Analyze(smartctl.Result{Data: o}, DefaultPolicy())
		if r.Health != tc.want || fmt.Sprint(get(t, r, "data_units_written").Value) != "9444732965739290427392000" {
			t.Error(tc, r)
		}
	}
}

func TestATANormalizedThreshold(t *testing.T) {
	o := fixture(t, "hdd")
	a := o.Child("ata_smart_attributes").Rows("table")[0]
	a["value"] = json.Number("5")
	a["thresh"] = json.Number("5")
	a.Child("flags")["prefailure"] = true
	if r := Analyze(smartctl.Result{Data: o}, DefaultPolicy()); r.Health != Critical || r.Recommendations[0] != backup {
		t.Fatal(r)
	}
}

func TestMissingAndFailed(t *testing.T) {
	for _, name := range []string{"hdd", "nvme", "sas", "ssd"} {
		o := fixture(t, name)
		delete(o, "temperature")
		delete(o.Child("nvme_smart_health_information_log"), "temperature")
		r := Analyze(smartctl.Result{Data: o}, DefaultPolicy())
		if r.Health != Unknown || r.Code() != 3 || r.Temperature != nil {
			t.Fatal(name, r)
		}
		o.Child("smart_status")["passed"] = false
		if got := Analyze(smartctl.Result{Data: o}, DefaultPolicy()); got.Code() != 2 {
			t.Fatal(got)
		}
	}
}

func TestPartialSnapshotFindings(t *testing.T) {
	accessErr := errors.New("access failed")
	for _, tc := range []struct {
		data, finding, want string
	}{
		{`{"device":{"protocol":"ATA"},"temperature":{"current":65}}`, "temperature", Critical},
		{`{"device":{"protocol":"NVMe"},"smart_status":{"nvme":{"value":8}}}`, "critical_warning", Critical},
		{`{"device":{"protocol":"SCSI"},"scsi_grown_defect_list":3}`, "scsi_grown", Warning},
		{`{"device":{"protocol":"SCSI"},"scsi_self_test_0":{"result":{"value":5}}}`, "last_attempt", Warning},
	} {
		t.Run(tc.finding, func(t *testing.T) {
			o, err := smartctl.Decode([]byte(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			r := Analyze(smartctl.Result{Data: o, Exit: 2, Err: accessErr}, DefaultPolicy())
			if r.Health != tc.want || r.Diagnostics != Partial ||
				get(t, r, tc.finding).Status != tc.want || get(t, r, "collection").Status != Unknown {
				t.Fatal(r)
			}
		})
	}
	r := Analyze(smartctl.Result{Exit: 2, Err: accessErr}, DefaultPolicy())
	if r.Code() != 3 || r.Diagnostics != Unavailable || len(r.Attributes) != 1 || r.Attributes[0].ID != "collection" {
		t.Fatal(r)
	}
}

func TestSamsungQVO(t *testing.T) {
	o := fixture(t, "870-qvo")
	r := Analyze(smartctl.Result{Data: o}, DefaultPolicy())
	if a := get(t, r, "data_written"); a.Unit != "bytes" || a.Value != int64(202312788129792) || !get(t, r, "ata_241").Detail {
		t.Fatal(r)
	}
	for _, a := range r.Attributes {
		if a.ID == "data_read" {
			t.Fatal("invented reads")
		}
	}
	for _, change := range []func(smartctl.Object){
		func(o smartctl.Object) { o["model_name"] = "Other SSD" },
		func(o smartctl.Object) { o["logical_block_size"] = json.Number("4096") },
		func(o smartctl.Object) {
			o.Child("ata_smart_attributes").Rows("table")[1].Child("raw")["string"] = "packed"
		},
	} {
		o := fixture(t, "870-qvo")
		change(o)
		r := Analyze(smartctl.Result{Data: o}, DefaultPolicy())
		for _, a := range r.Attributes {
			if a.ID == "data_written" || a.ID == "ata_241" && a.Detail {
				t.Fatal(r)
			}
		}
	}
}

func TestATAStatistics(t *testing.T) {
	o := fixture(t, "870-qvo")
	stats, err := smartctl.Decode([]byte(`{"ata_device_statistics":{"pages":[{"number":1,"table":[
 {"offset":24,"value":1234,"flags":{"valid":true}},
 {"offset":40,"value":0,"flags":{"valid":true}}
 ]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	o["ata_device_statistics"] = stats["ata_device_statistics"]
	r := Analyze(smartctl.Result{Data: o}, DefaultPolicy())
	if get(t, r, "data_written").Value != int64(1234*512) || get(t, r, "data_read").Value != int64(0) {
		t.Fatal(r)
	}
	if n, ok := ataBytes(o, 4096, 24); !ok || n != 1234*4096 {
		t.Fatal(n)
	}
	write := o.Child("ata_device_statistics").Rows("pages")[0].Rows("table")[0]
	write.Child("flags")["valid"] = false
	if _, ok := ataBytes(o, 512, 24); ok {
		t.Fatal("invalid field")
	}
	write.Child("flags")["valid"] = true
	write["value"] = json.Number("9223372036854775807")
	if _, ok := ataBytes(o, 512, 24); ok {
		t.Fatal("overflow")
	}
}
