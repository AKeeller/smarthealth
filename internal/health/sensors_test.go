package health

import (
	"maps"
	"strings"
	"testing"

	"smarthealth/internal/smartctl"
)

func TestNVMeSensorSlots(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want map[string]int64
	}{
		{`[null,0,37,37,-100,200,"42",44,55]`, map[string]int64{
			"temperature_sensor_2": 0, "temperature_sensor_3": 37,
			"temperature_sensor_4": 37, "temperature_sensor_5": -100,
			"temperature_sensor_6": 200, "temperature_sensor_8": 44,
		}},
		{`[-101,201,null,10.5,false,{},9223372036854775808]`, nil},
		{`null`, nil},
		{`"unknown"`, nil},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			o := fixture(t, "nvme")
			values, err := smartctl.Decode([]byte(`{"sensors":` + tc.raw + `}`))
			if err != nil {
				t.Fatal(err)
			}
			o.Child("nvme_smart_health_information_log")["temperature_sensors"] = values["sensors"]
			r := Analyze(smartctl.Result{Data: o}, DefaultPolicy())
			if r.Code() != 0 || r.Diagnostics != Complete || *r.Temperature != 37 {
				t.Fatal(r)
			}
			got := make(map[string]int64)
			for _, a := range r.Attributes {
				if !strings.HasPrefix(a.ID, "temperature_sensor_") {
					continue
				}
				if !a.Detail || a.Status != Info || a.Unit != "°C" || a.Category != "thermal" {
					t.Fatal(a)
				}
				got[a.ID] = a.Value.(int64)
			}
			if !maps.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNVMeSensorDoesNotReplaceMissingComposite(t *testing.T) {
	o := fixture(t, "rtl9210b")
	delete(o, "temperature")
	delete(o.Child("nvme_smart_health_information_log"), "temperature")
	r := Analyze(smartctl.Result{Data: o}, DefaultPolicy())
	if r.Temperature != nil || r.Code() != 3 || r.Diagnostics != Partial ||
		get(t, r, "temperature_sensor_1").Value != int64(49) {
		t.Fatal(r)
	}
}
