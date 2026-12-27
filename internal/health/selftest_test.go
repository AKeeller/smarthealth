package health

import (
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
