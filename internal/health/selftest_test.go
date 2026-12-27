package health

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"smarthealth/internal/smartctl"
)

func TestSelfTestResults(t *testing.T) {
	for _, tc := range []struct {
		protocol string
		log      string
		want     string
	}{
		{"SCSI", `{"scsi_self_test_0":{"result":{"value":7}}}`, Warning},
		{"SCSI", `{"scsi_self_test_0":{"result":{"value":8,"string":"Reserved(8)"}}}`, Unknown},
		{"ATA", `{"ata_smart_self_test_log":{"standard":{"table":[{"status":{"value":128}}]}}}`, Warning},
		{"NVMe", `{"nvme_self_test_log":{"table":[{"self_test_result":{"value":7}}]}}`, Warning},
		{"NVMe", `{"nvme_self_test_log":{"table":[{"self_test_result":{"value":8}}]}}`, Unknown},
	} {
		o, err := smartctl.Decode([]byte(tc.log))
		if err != nil {
			t.Fatal(err)
		}
		r := Report{Protocol: tc.protocol, Health: Good}
		r.tests(o)
		a := get(t, r, "last_attempt")
		if a.Status != tc.want || (r.Health == Warning) != (tc.want == Warning) || (a.Value == "Failed") != (tc.want == Warning) {
			t.Errorf("%s %s: %+v", tc.protocol, tc.log, r)
		}
	}
}

func TestNewestPassedSelfTest(t *testing.T) {
	o, err := smartctl.Decode([]byte(`{
		"scsi_self_test_0":{"result":{"value":5},"power_on_time":{"hours":400}},
		"scsi_self_test_1":{"result":{"value":1},"power_on_time":{"hours":300}},
		"scsi_self_test_2":{"result":{"value":0},"power_on_time":{"hours":200}},
		"scsi_self_test_3":{"result":{"value":0},"power_on_time":{"hours":100}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	r := Report{Protocol: "SCSI", Health: Good}
	r.tests(o)
	if len(r.Attributes) != 2 || r.Health != Warning ||
		!strings.Contains(get(t, r, "last_attempt").Interpretation, "400 h") ||
		!strings.Contains(get(t, r, "last_success").Interpretation, "200 h") {
		t.Fatal(r)
	}
}

func BenchmarkSCSISelfTestHistory(b *testing.B) {
	o, err := smartctl.Decode([]byte(`{"scsi_self_test_0":{"code":{"string":"Short"},"result":{"value":0},"power_on_time":{"hours":100}}}`))
	if err != nil {
		b.Fatal(err)
	}
	for i := 1; i < 20; i++ {
		o[fmt.Sprintf("scsi_self_test_%d", i)] = o["scsi_self_test_0"]
	}
	b.ReportAllocs()
	for b.Loop() {
		r := Report{Protocol: "SCSI"}
		r.tests(o)
	}
}

func TestActiveSelfTestAfterAbort(t *testing.T) {
	for protocol, data := range map[string]string{
		"NVMe": `{"nvme_self_test_log":{"current_self_test_operation":{"value":1},
			"table":[{"self_test_result":{"value":2}}]}}`,
		"ATA": `{"ata_smart_data":{"self_test":{"status":{"value":249}}},
			"ata_smart_self_test_log":{"standard":{"table":[{"status":{"value":25}}]}}}`,
		"SCSI": `{"scsi_self_test_status":{"in_progress":true},
			"scsi_self_test_0":{"result":{"value":2}}}`,
	} {
		t.Run(protocol, func(t *testing.T) {
			o, err := smartctl.Decode([]byte(data))
			if err != nil {
				t.Fatal(err)
			}
			r := Report{Protocol: protocol}
			r.tests(o)
			if get(t, r, "test_running").Value != "Running" || get(t, r, "last_attempt").Value != "Aborted" || slices.Contains(r.Recommendations, manual) {
				t.Fatal(r)
			}
		})
	}
	r := Analyze(smartctl.Result{Data: fixture(t, "usb-sata")}, DefaultPolicy())
	if !slices.Contains(r.Recommendations, manual) {
		t.Fatal("expected a follow-up suggestion for an aborted test with no active test")
	}
}
