package health

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"smarthealth/internal/smartctl"
)

// Identify the available log and estimate how many findings it will produce.
func coreLog(o smartctl.Object) (protocol string, fields int) {
	switch {
	case o["nvme_smart_health_information_log"] != nil:
		return "NVMe", len(o.Child("nvme_smart_health_information_log"))
	case o["ata_smart_attributes"] != nil:
		table, _ := o.Child("ata_smart_attributes")["table"].([]any)
		return "ATA", len(table)
	case o["scsi_error_counter_log"] != nil:
		return "SCSI", len(o.Child("scsi_error_counter_log"))
	}
	return "", 0
}

func Analyze(in smartctl.Result, p Policy) Report {
	o := in.Data
	dev := o.Child("device")
	logProtocol, fields := coreLog(o)
	r := Report{
		Device:     in.Device.Path,
		DeviceType: cmp.Or(in.Device.Type, dev.Text("type")),
		Protocol:   cmp.Or(dev.Text("protocol"), logProtocol),
		Model:      cmp.Or(o.Text("model_name"), o.Text("scsi_model_name"), o.Text("scsi_product")),
		Exit:       in.Exit, Health: Good, Diagnostics: Complete, Recommendations: []string{},
	}
	if fields > 0 {
		// Allow for status, temperature, hours, power cycles and error history.
		r.Attributes = make([]Attribute, 0, fields+5)
	}
	if n, ok := o.Child("user_capacity").Int("bytes"); ok && n > 0 {
		r.Capacity = &n
	}
	if in.Err != nil {
		r.missing("collection", "Collection", in.Err.Error())
	}
	support := o.Child("smart_support")
	disabled := support["enabled"] == false || support["available"] == false || o["smart_support"] == false
	if disabled {
		r.missing("support", "SMART support", "Unsupported or disabled")
	}
	if passed, ok := o.Child("smart_status")["passed"].(bool); ok {
		r.Passed = &passed
		if passed {
			r.add("smart_status", "SMART health", "manufacturer", "Passed", "", Good, "Manufacturer assessment")
		} else {
			r.add("smart_status", "SMART health", "manufacturer", "Failed", "", Critical, "Manufacturer reports failure")
			r.advise(backup)
		}
	} else if in.Err == nil {
		r.missing("smart_status", "SMART health", "No manufacturer assessment")
	}
	r.flags()
	// A failed command may still return individual measurements. Suppress
	// missing-field noise on access failures, but assess any evidence we got.
	expectCore := logProtocol != "" || (o != nil && !disabled && (in.Err == nil || r.Passed != nil))
	if expectCore || o["temperature"] != nil {
		r.thermal(o, p)
	}
	core := false
	switch r.Protocol {
	case "NVMe":
		if expectCore || o.Child("smart_status")["nvme"] != nil {
			core = r.nvme(o, p)
		}
	case "ATA":
		core = r.ata(o, p)
	case "SCSI":
		core = r.scsi(o)
	}
	if r.Protocol != "NVMe" {
		if n, ok := o.Child("power_on_time").Int("hours"); ok && n >= 0 {
			r.add("power_on_hours", "Power-on hours", "usage", n, "h", Info, "Lifetime operation")
		}
		if n, ok := o.Int("power_cycle_count"); ok && n >= 0 {
			r.add("power_cycles", "Power cycles", "power", n, "", Info, "Lifetime power cycles")
			r.detail()
		}
	}
	r.tests(o)
	if !core && expectCore {
		r.missing("coverage", "Core diagnostics", "Insufficient SMART measurements")
	}
	if !core || r.Temperature == nil || r.Passed == nil || disabled || in.Err != nil {
		if r.Health == Good {
			r.Health = Unknown
		}
		if !core && r.Passed == nil && r.Temperature == nil && r.Health == Unknown {
			r.Diagnostics = Unavailable
		} else {
			r.Diagnostics = Partial
		}
	}
	if r.Diagnostics != Complete && in.Err == nil {
		r.advise("Check SMART access, device type and bridge support.")
	}
	if slices.Contains(r.Recommendations, backup) {
		r.Recommendations = append([]string{backup}, slices.DeleteFunc(r.Recommendations, func(s string) bool { return s == backup || s == manual })...)
	}
	return r
}

func (r *Report) tests(o smartctl.Object) {
	var rows []smartctl.Object
	var running bool
	switch r.Protocol {
	case "NVMe":
		log := o.Child("nvme_self_test_log")
		op, ok := log.Child("current_self_test_operation").Int("value")
		running = ok && op > 0
		rows = log.Rows("table")
	case "ATA":
		status, ok := o.Child("ata_smart_data").Child("self_test").Child("status").Int("value")
		running = ok && status>>4 == 15
		log := o.Child("ata_smart_self_test_log")
		rows = log.Child("extended").Rows("table")
		if len(rows) == 0 {
			rows = log.Child("standard").Rows("table")
		}
	case "SCSI":
		running = o.Child("scsi_self_test_status")["in_progress"] == true
		const maxTests = 20
		rows = make([]smartctl.Object, 0, maxTests)
		for i := range maxTests {
			if row := o.Child("scsi_self_test_" + strconv.Itoa(i)); row != nil {
				rows = append(rows, row)
			}
		}
	}
	if running {
		r.add("test_running", "Current self-test", "diagnostics", "Running", "", Unknown, "Await completion")
	}
	for i, row := range rows {
		kind, res := row.Child("type"), row.Child("status")
		switch r.Protocol {
		case "NVMe":
			kind, res = row.Child("self_test_code"), row.Child("self_test_result")
		case "SCSI":
			kind, res = row.Child("code"), row.Child("result")
		}
		code, ok := res.Int("value")
		if r.Protocol == "ATA" {
			ok = ok && code >= 0 && code <= 255
			code >>= 4
		}
		// After the latest attempt, only the first success is reported.
		if i > 0 && (!ok || code != 0) {
			continue
		}
		label := cmp.Or(kind.Text("string"), "Self-test")
		status, value := Unknown, "Incomplete"
		switch {
		case !ok:
			value = "Unknown"
		case code == 0:
			status, value = Good, "Passed"
		case r.Protocol == "NVMe" && code >= 5 && code <= 7,
			r.Protocol == "SCSI" && code >= 4 && code <= 7,
			r.Protocol == "ATA" && code >= 4 && code <= 8:
			status, value = Warning, "Failed"
		case code == 15:
			value = "Running"
		case code == 1 || code == 2 || r.Protocol == "NVMe" && (code == 3 || code == 4 || code == 8 || code == 9):
			value = "Aborted"
		}
		msg := strings.TrimSpace(label + " " + res.Text("string"))
		hours, recorded := row.Int("power_on_hours")
		switch r.Protocol {
		case "ATA":
			hours, recorded = row.Int("lifetime_hours")
		case "SCSI":
			hours, recorded = row.Child("power_on_time").Int("hours")
		}
		if recorded && hours >= 0 {
			msg += fmt.Sprintf(" at %d h", hours)
		}
		if i == 0 {
			r.add("last_attempt", "Last self-test", "diagnostics", value, "", status, msg)
			if status == Warning {
				r.advise("Verify backups and investigate the latest self-test failure.")
			}
			if status == Unknown && code != 15 && !running {
				r.advise(manual)
			}
		}
		if status == Good {
			r.add("last_success", "Last passed test", "diagnostics", label, "", Good, msg)
			if i == 0 {
				r.detail()
			}
			return
		}
	}
	if len(rows) > 0 {
		r.add("last_success", "Last passed test", "diagnostics", nil, "", Unknown, "No success in available history")
	}
}
