package health

import (
	"encoding/json"
	"math/big"
	"strconv"
	"strings"

	"smarthealth/internal/smartctl"
)

func (r *Report) criticalBits(n int64) {
	var messages []string
	for bit, msg := range []string{"Low spare", "Temperature outside limits", "Reliability degraded", "Media read-only", "Volatile memory backup failed", "Persistent memory unreliable", "Reserved bit 6", "Reserved bit 7"} {
		if n&(1<<bit) != 0 {
			messages = append(messages, msg)
		}
	}
	status, msg := Good, "No active warnings"
	if n != 0 {
		status, msg = Critical, strings.Join(messages, ", ")
		if n&2 != 0 {
			r.advise("Check controller temperature and operating limits.")
		}
		if n&^2 != 0 {
			r.advise(backup)
		}
	}
	r.add("critical_warning", "Critical warning", "manufacturer", n, "mask", status, msg)
}

func (r *Report) nvme(o smartctl.Object, p Policy) bool {
	r.SSD = true
	log := o.Child("nvme_smart_health_information_log")
	mask, ok := log.Int("critical_warning")
	if ok && (mask < 0 || mask > 255) {
		r.missing("mask_invalid", "Warning mask", "Invalid log value")
		ok = false
	}
	if alt, found := o.Child("smart_status").Child("nvme").Int("value"); found && alt >= 0 && alt <= 255 {
		if !ok {
			mask, ok = alt, true
		} else if mask != alt {
			r.missing("mask_conflict", "Warning masks", "Inconsistent readings")
			mask |= alt
		}
	}
	if !ok {
		r.missing("critical_warning", "Critical warning", "Warning mask unavailable")
		ok = false
	} else {
		r.criticalBits(mask)
	}
	spare, s := log.Int("available_spare")
	limit, l := log.Int("available_spare_threshold")
	s = s && spare >= 0 && spare <= 100
	l = l && limit >= 0 && limit <= 100
	if s {
		status, msg := Unknown, "Threshold unavailable"
		if l {
			status, msg = Good, "At or above threshold"
			if spare < limit {
				status, msg = Critical, "Below spare threshold"
				r.advise(backup)
			}
		}
		r.add("available_spare", "Available spare", "endurance", spare, "%", status, msg)
	} else {
		r.missing("available_spare", "Available spare", "Missing or invalid")
	}
	if l {
		r.add("available_spare_threshold", "Spare threshold", "endurance", limit, "%", Info, "Manufacturer threshold")
		r.detail()
	} else {
		r.missing("available_spare_threshold", "Spare threshold", "Missing or invalid")
	}
	used, u := log.Int("percentage_used")
	u = u && used >= 0 && used <= 255
	if u {
		r.wear(used, p)
	} else {
		r.missing("percentage_used", "Percentage used", "Missing or invalid")
	}
	media := false
	for _, c := range []struct {
		id, name, unit, category, msg string
		detail                        bool
	}{
		{"data_units_read", "Data read", "bytes", "usage", "Lifetime host reads", false},
		{"data_units_written", "Data written", "bytes", "usage", "Lifetime host writes", false},
		{"host_reads", "Host read commands", "", "usage", "Lifetime read commands", true},
		{"host_writes", "Host write commands", "", "usage", "Lifetime write commands", true},
		{"controller_busy_time", "Controller busy time", "min", "usage", "Processing I/O", true},
		{"power_on_hours", "Power-on hours", "h", "usage", "Lifetime operation", false},
		{"power_cycles", "Power cycles", "", "power", "Lifetime power cycles", false},
		{"unsafe_shutdowns", "Unsafe shutdowns", "", "power", "Unclean shutdown history", false},
		{"media_errors", "Media errors", "", "media", "Media or integrity errors recorded", false},
		{"num_err_log_entries", "Error log entries", "", "diagnostics", "Historical entries; inspect error log", true},
		{"warning_temp_time", "Warning temp time", "min", "thermal", "Past temperature warnings", true},
		{"critical_comp_time", "Critical temp time", "min", "thermal", "Past critical temperatures", true},
	} {
		raw, _ := log[c.id].(json.Number)
		n, valid := new(big.Int).SetString(raw.String(), 10)
		if !valid || n.Sign() < 0 || n.BitLen() > 128 {
			if c.id == "media_errors" || log[c.id] != nil || c.id == "unsafe_shutdowns" || c.id == "num_err_log_entries" {
				r.missing(c.id, c.name, "Missing or invalid counter")
			}
			continue
		}
		if c.unit == "bytes" {
			n.Mul(n, big.NewInt(512000))
		}
		if c.id == "data_units_written" {
			r.writes = writeCounter{n, c.id}
		}
		if c.id == "media_errors" {
			media = true
		}
		if c.category == "usage" || c.id == "power_cycles" {
			r.add(c.id, c.name, c.category, n, c.unit, Info, c.msg)
		} else if n.Sign() == 0 {
			r.add(c.id, c.name, c.category, n, c.unit, Good, "No recorded events")
		} else if c.id == "media_errors" {
			r.add(c.id, c.name, c.category, n, c.unit, Warning, c.msg)
			r.advise("Verify backups and review media integrity errors.")
		} else {
			r.advisory(c.id, c.name, c.category, n, c.unit, c.msg)
			switch c.category {
			case "power":
				r.advise("Check for recurring unsafe shutdowns.")
			case "thermal":
				r.advise("Review past cooling problems.")
			default:
				r.advise("Inspect NVMe error log entries for context.")
			}
		}
		if c.detail {
			r.detail()
		}
	}
	r.nvmeSensors(log)
	return ok && s && l && u && media
}

// smartctl indexes the eight optional NVMe sensors by slot. A gap does not
// renumber the remaining sensors or affect the composite temperature grade.
func (r *Report) nvmeSensors(log smartctl.Object) {
	sensors, _ := log["temperature_sensors"].([]any)
	for i, value := range sensors[:min(len(sensors), 8)] {
		n, _ := value.(json.Number)
		c, err := n.Int64()
		if err != nil || !validTemperature(c) {
			continue
		}
		slot := strconv.Itoa(i + 1)
		r.add("temperature_sensor_"+slot, "Temperature sensor "+slot, "thermal", c, "°C", Info, "Individual NVMe sensor")
		r.detail()
	}
}
