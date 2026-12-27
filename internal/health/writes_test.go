package health

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"smarthealth/internal/smartctl"
)

// Add synthetic matching metadata in memory only. Recorded fixtures remain
// anonymous and contain no capture times.
func timedCapture(t *testing.T, name string, seconds int64) smartctl.Result {
	t.Helper()
	o := fixture(t, name)
	o["serial_number"] = "SYNTHETIC-01"
	o["local_time"] = map[string]any{"time_t": json.Number(strconv.FormatInt(seconds, 10))}
	return smartctl.Result{Data: o}
}

func TestDailyNVMeWrites(t *testing.T) {
	const key = "nvme_smart_health_information_log"
	for _, tc := range []struct {
		name, old, current, want string
		seconds                  int64
	}{
		{"zero", "0", "0", "0", 86400},
		{"half-day above 64 bits", "18446744073709551616", "18446744073709551617", "1024000", 43200},
		{"round once", "1", "2", "170667", 3 * 86400},
		{"one minute", "0", "1", "737280000", 60},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := timedCapture(t, "nvme", 100)
			current := timedCapture(t, "nvme", 100+tc.seconds)
			old.Device.Path, current.Device.Path = "/dev/nvme0", "/dev/nvme2"
			old.Data.Child("smart_status")["passed"] = false
			old.Data.Child(key)["data_units_written"] = json.Number(tc.old)
			current.Data.Child(key)["data_units_written"] = json.Number(tc.current)
			r, err := AnalyzeSince(current, old, DefaultPolicy())
			if err != nil {
				t.Fatal(err)
			}
			a := get(t, r, "daily_writes")
			if a.Status != Info || a.Unit != "bytes/day" || fmt.Sprint(a.Value) != tc.want {
				t.Fatal(a)
			}
			raw, err := json.Marshal(r)
			if err != nil || strings.Contains(string(raw), "SYNTHETIC") || strings.Contains(string(raw), "time_t") {
				t.Fatal("leaked matching data", err, string(raw))
			}
			r.Attributes = r.Attributes[:len(r.Attributes)-1]
			if !reflect.DeepEqual(r, Analyze(current, DefaultPolicy())) {
				t.Fatal("comparison changed current assessment or lifetime counter", r)
			}
		})
	}
}

func TestDailyATAWrites(t *testing.T) {
	for _, source := range []string{"870-qvo", "devstat"} {
		t.Run(source, func(t *testing.T) {
			old, current := timedCapture(t, "870-qvo", 100), timedCapture(t, "870-qvo", 86500)
			for i, o := range []smartctl.Object{old.Data, current.Data} {
				delete(o, "serial_number")
				o["wwn"] = map[string]any{"naa": json.Number("5"), "oui": json.Number("1"), "id": json.Number("2")}
				if source == "devstat" {
					addATAWriteStats(t, o, i)
				} else {
					raw := o.Child("ata_smart_attributes").Rows("table")[1].Child("raw")
					raw["value"], raw["string"] = json.Number(strconv.Itoa(i)), strconv.Itoa(i)
				}
			}
			r, err := AnalyzeSince(current, old, DefaultPolicy())
			if err != nil || fmt.Sprint(get(t, r, "daily_writes").Value) != "512" {
				t.Fatal(r, err)
			}
		})
	}
}

func addATAWriteStats(t *testing.T, o smartctl.Object, count int) {
	t.Helper()
	stats, err := smartctl.Decode(fmt.Appendf(nil, `{"pages":[{"number":1,"table":[{"offset":24,"value":%d}]}]}`, count))
	if err != nil {
		t.Fatal(err)
	}
	o["ata_device_statistics"] = map[string]any(stats)
}

func TestDailyWritesRequireComparableCaptures(t *testing.T) {
	const key = "nvme_smart_health_information_log"
	for _, tc := range []struct {
		name string
		edit func(old, current smartctl.Object)
	}{
		{"missing serial", func(a, b smartctl.Object) { delete(a, "serial_number") }},
		{"different serial", func(a, b smartctl.Object) { a["serial_number"] = "SYNTHETIC-02" }},
		{"redacted", func(a, b smartctl.Object) { a["serial_number"], b["serial_number"] = "REDACTED", "REDACTED" }},
		{"placeholder", func(a, b smartctl.Object) { a["serial_number"], b["serial_number"] = "00000", "00000" }},
		{"masked serial", func(a, b smartctl.Object) { a["serial_number"], b["serial_number"] = "[XXXX]", "[XXXX]" }},
		{"conflicting WWN", func(a, b smartctl.Object) {
			a["wwn"] = map[string]any{"naa": json.Number("5"), "oui": json.Number("1"), "id": json.Number("2")}
			b["wwn"] = map[string]any{"naa": json.Number("5"), "oui": json.Number("1"), "id": json.Number("3")}
		}},
		{"different model", func(a, b smartctl.Object) { a["model_name"] = "Other model" }},
		{"capacity changed", func(a, b smartctl.Object) { b.Child("user_capacity")["bytes"] = json.Number("512") }},
		{"different namespaces", func(a, b smartctl.Object) {
			a.Child(key)["nsid"], b.Child(key)["nsid"] = json.Number("1"), json.Number("-1")
		}},
		{"unknown scope", func(a, b smartctl.Object) { a["nvme_number_of_namespaces"] = json.Number("2") }},
		{"missing total", func(a, b smartctl.Object) { delete(a.Child(key), "data_units_written") }},
		{"reset", func(a, b smartctl.Object) { b.Child(key)["data_units_written"] = json.Number("0") }},
		{"missing time", func(a, b smartctl.Object) { delete(b, "local_time") }},
		{"negative time", func(a, b smartctl.Object) { a.Child("local_time")["time_t"] = json.Number("-1") }},
		{"equal times", func(a, b smartctl.Object) { b["local_time"] = a["local_time"] }},
		{"reversed times", func(a, b smartctl.Object) { b.Child("local_time")["time_t"] = json.Number("99") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old, current := timedCapture(t, "nvme", 100), timedCapture(t, "nvme", 101)
			old.Device.Path, current.Device.Path = "/dev/nvme0", "/dev/nvme0"
			current.Data.Child("smart_status")["passed"] = false
			tc.edit(old.Data, current.Data)
			assertRateUnavailable(t, current, old)
		})
	}
}

func TestDailyWritesRejectDifferentATAUnits(t *testing.T) {
	old, current := timedCapture(t, "870-qvo", 100), timedCapture(t, "870-qvo", 101)
	addATAWriteStats(t, old.Data, 1)
	assertRateUnavailable(t, current, old)
	addATAWriteStats(t, current.Data, 2)
	current.Data["logical_block_size"] = json.Number("4096")
	assertRateUnavailable(t, current, old)
	old.Data["logical_block_size"] = json.Number("4096")
	old.Data["rotation_rate"] = json.Number("7200")
	assertRateUnavailable(t, current, old)
}

func TestWriteNamespaceScope(t *testing.T) {
	const broadcast = `{"nvme_smart_health_information_log":{"nsid":-1}}`
	const first = `{"nvme_smart_health_information_log":{"nsid":1}}`
	const legacy = `{"nvme_namespaces":[{"id":1}]}`
	const noScope = `{"device":{"protocol":"NVMe"}}`
	for _, tc := range []struct {
		a, b string
		same bool
	}{
		{broadcast, broadcast, true},
		{first, first, true},
		{broadcast, first, false},
		{first, legacy, false},
		{legacy, legacy, true},
		{legacy, `{"nvme_namespaces":[{"id":2}]}`, false},
		{legacy, `{"nvme_namespaces":[{"id":1},{"id":2}]}`, false},
		{legacy, `{"nvme_number_of_namespaces":2}`, false},
		{legacy, `{"nvme_namespaces":[{"id":1},null]}`, false},
		{`{"nvme_namespaces":[null]}`, noScope, false},
		{`{"nvme_number_of_namespaces":"2"}`, noScope, false},
		{`{"nvme_number_of_namespaces":0}`, noScope, false},
		{`{"nvme_number_of_namespaces":1}`, noScope, true},
	} {
		a, err := smartctl.Decode([]byte(tc.a))
		if err != nil {
			t.Fatal(err)
		}
		b, err := smartctl.Decode([]byte(tc.b))
		if err != nil {
			t.Fatal(err)
		}
		if sameNamespace(a, b) != tc.same || sameNamespace(b, a) != tc.same {
			t.Errorf("namespace match for %s and %s should be %t", tc.a, tc.b, tc.same)
		}
	}
}

func assertRateUnavailable(t *testing.T, current, old smartctl.Result) {
	t.Helper()
	got, err := AnalyzeSince(current, old, DefaultPolicy())
	if err == nil || strings.Contains(err.Error(), "SYNTHETIC") || !reflect.DeepEqual(got, Analyze(current, DefaultPolicy())) {
		t.Fatal("expected an unchanged assessment and a non-identifying error", got, err)
	}
}
