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
