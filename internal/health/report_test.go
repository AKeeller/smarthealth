package health

import (
	"fmt"
	"os"
	"smarthealth/internal/smartctl"
	"testing"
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

func fixture(t *testing.T, name string) smartctl.Object {
	t.Helper()
	b, err := os.ReadFile("../../testdata/fixtures/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	o, err := smartctl.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	return o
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
	f.Fuzz(func(t *testing.T, b []byte) {
		if o, err := smartctl.Decode(b); err == nil {
			Analyze(smartctl.Result{Data: o}, DefaultPolicy())
		}
	})
}
