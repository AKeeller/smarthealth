package health

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"smarthealth/internal/smartctl"
)

type ataCounter struct {
	id                                      int64
	name, category, status, message, action string
}

var counters = map[string]ataCounter{
	"Reallocated_Sector_Ct":   {5, "Reallocated sectors", "media", Warning, "Remapping recorded", monitor},
	"Current_Pending_Sector":  {197, "Pending sectors", "media", Critical, "Potentially unreadable sectors", backup},
	"Offline_Uncorrectable":   {198, "Offline uncorrectable", "media", Critical, "Uncorrectable reads recorded", backup},
	"Reported_Uncorrect":      {187, "Reported errors", "media", Warning, "Uncorrectable errors reported", monitor},
	"Uncorrectable_Error_Cnt": {187, "Uncorrectable errors", "media", Warning, "Uncorrectable errors recorded", monitor},
	"Spin_Retry_Count":        {10, "Spin retries", "mechanical", Warning, "Spin-up retries recorded", "Check disk power and spin-up reliability."},
	"UDMA_CRC_Error_Count":    {199, "UDMA CRC errors", "communication", Info, "Historical interface errors", "Check cable and connection if CRC errors recur."},
	"CRC_Error_Count":         {199, "CRC errors", "communication", Info, "Historical interface errors", "Check cable and connection if CRC errors recur."},
}

// ATA Device Statistics page 1 uses logical sectors at fixed byte offsets.
// Skip invalid and normalized fields, including counters too large for int64 bytes.
func ataBytes(o smartctl.Object, size, offset int64) (int64, bool) {
	if size < 512 || size&(size-1) != 0 {
		return 0, false
	}
	for _, page := range o.Child("ata_device_statistics").Rows("pages") {
		if number, _ := page.Int("number"); number != 1 {
			continue
		}
		for _, entry := range page.Rows("table") {
			if pos, _ := entry.Int("offset"); pos != offset {
				continue
			}
			flags := entry.Child("flags")
			count, ok := entry.Int("value")
			if ok && flags["valid"] != false && flags["normalized"] != true && count >= 0 && count <= math.MaxInt64/size {
				return count * size, true
			}
		}
	}
	return 0, false
}

func (r *Report) ata(o smartctl.Object, p Policy) bool {
	rpm, known := o.Int("rotation_rate")
	hdd, ssd := known && rpm > 0, known && rpm == 0
	r.SSD = ssd
	var reallocated, pending, offline bool
	sectorSize, _ := o.Int("logical_block_size")
	read, hasRead := ataBytes(o, sectorSize, 0x28)
	written, hasWritten := ataBytes(o, sectorSize, 0x18)
	writeSource := "ata_device_statistics"
	qvo := ssd && strings.HasPrefix(r.Model, "Samsung SSD 870 QVO ") && sectorSize == 512
	for _, a := range o.Child("ata_smart_attributes").Rows("table") {
		id, valid := a.Int("id")
		name := a.Text("name")
		if !valid || id < 1 || id > 255 {
			r.missing("ata_invalid", "ATA attribute", "Invalid attribute ID")
			continue
		}
		key := fmt.Sprintf("ata_%d", id)
		label := strings.ReplaceAll(name, "_", " ")
		if label == "" {
			label = key
		}
		norm, nok := a.Int("value")
		threshold, tok := a.Int("thresh")
		if a.Text("when_failed") == "now" || (nok && tok && threshold > 0 && norm <= threshold) {
			status := Warning
			if a.Child("flags")["prefailure"] == true {
				status = Critical
				r.advise(backup)
			} else {
				r.advise("Review manufacturer threshold violations.")
			}
			r.add(key+"_threshold", label, "manufacturer", "Failed", "", status, "Normalized threshold reached")
		} else if a.Text("when_failed") == "past" {
			r.advisory(key+"_past", label, "manufacturer", "Past", "", "Historical threshold violation")
		}
		kingston := strings.HasPrefix(r.Model, "KINGSTON SKC100S3") || strings.HasPrefix(r.Model, "KINGSTON SKC300S37A")
		indexed := ssd && id == 231 && name == "SSD_Life_Left" && kingston &&
			o["in_smartctl_database"] == true && nok && norm >= 1 && norm <= 100
		if indexed {
			status := Good
			if norm <= 100-p.High {
				status = Warning
				r.advise("Plan preventive SSD replacement.")
			}
			r.add("ssd_life", "SSD life left", "endurance", norm, "", status, "Kingston life index, 100 best, 1 worst")
		}
		raw := a.Child("raw")
		n, ok := raw.Int("value")
		if !ok || n < 0 {
			r.missing(key, label, "Raw value unavailable")
			continue
		}
		// Composite raw encodings are unsafe to interpret as event counts.
		simple := raw.Text("string") == "" || raw.Text("string") == strconv.FormatInt(n, 10)
		if c, found := counters[name]; found && id == c.id && simple && (id != 10 || hdd) {
			switch id {
			case 5:
				reallocated = true
			case 197:
				pending = true
			case 198:
				offline = true
			}
			switch {
			case n == 0:
				r.add(key, c.name, c.category, n, "", Good, "No recorded events")
			case id == 199:
				r.advisory(key, c.name, c.category, n, "", c.message)
				r.advise(c.action)
			default:
				r.add(key, c.name, c.category, n, "", c.status, c.message)
				r.advise(c.action)
			}
			continue
		}
		switch {
		case id == 188 && name == "Command_Timeout":
			if n != 0 {
				r.advisory(key, "Command timeout", "communication", n, "", "Timeout history; raw value may be packed")
				r.advise("Check power and connections for command timeouts.")
			} else {
				r.add(key, "Command timeout", "communication", n, "", Good, "No timeouts recorded")
			}
		case id == 241 && name == "Total_LBAs_Written", id == 242 && name == "Total_LBAs_Read":
			// Samsung attribute 241 counts 512-byte host writes on the 870 QVO.
			msg := "Lifetime counter; vendor unit unverified"
			if qvo && id == 241 && simple && n < 1<<48 {
				if !hasWritten {
					written, hasWritten = n*512, true
					writeSource = key
				}
				msg = "512 bytes per LBA"
			}
			r.add(key, label, "usage", n, "", Info, msg)
			if id == 241 && hasWritten || id == 242 && hasRead {
				r.detail()
			}
		case id == 9 && name == "Power_On_Hours" && simple && o.Child("power_on_time")["hours"] == nil:
			r.add("power_on_hours", "Power-on hours", "usage", n, "h", Info, "Lifetime operation")
		case id == 12 && name == "Power_Cycle_Count" && simple && o["power_cycle_count"] == nil:
			r.add("power_cycles", "Power cycles", "power", n, "", Info, "Lifetime power cycles")
		case ssd && (name == "Wear_Leveling_Count" || name == "Media_Wearout_Indicator" || name == "SSD_Life_Left") && nok && !indexed:
			r.add(key, label, "endurance", norm, "", Info, "Normalized wear indicator; vendor scale")
		default:
			r.add(key, label, "vendor", n, "", Info, "Vendor-specific raw value")
			r.detail()
		}
	}
	if hasRead {
		r.add("data_read", "Data read", "usage", read, "bytes", Info, "Lifetime host reads")
	}
	if hasWritten {
		r.writes = writeCounter{big.NewInt(written), writeSource}
		r.add("data_written", "Data written", "usage", written, "bytes", Info, "Lifetime host writes")
	}
	for _, kind := range []string{"extended", "summary"} {
		if count, ok := o.Child("ata_smart_error_log").Child(kind).Int("count"); ok && count >= 0 {
			if count > 0 {
				r.advisory("ata_errors", "Error log entries", "diagnostics", count, "", "Historical ATA errors")
				r.advise("Inspect ATA error history for recent failures.")
			} else {
				r.add("ata_errors", "Error log entries", "diagnostics", count, "", Good, "No logged ATA errors")
				r.detail()
			}
			break
		}
	}
	return reallocated && (ssd || pending && offline)
}

func (r *Report) scsi(o smartctl.Object) bool {
	complete := true
	for _, op := range []string{"read", "write", "verify", "grown"} {
		n, ok := o.Child("scsi_error_counter_log").Child(op).Int("total_uncorrected_errors")
		name := "Uncorrected " + op + " errors"
		if op == "grown" {
			name = "Grown defects"
			n, ok = o.Int("scsi_grown_defect_list")
		}
		if !ok || n < 0 {
			if op == "read" || op == "write" {
				complete = false
			}
			continue
		}
		status, msg := Good, "No recorded events"
		if n > 0 {
			status, msg = Warning, "Historical media events"
			r.advise(monitor)
		}
		r.add("scsi_"+op, name, "media", n, "", status, msg)
	}
	return complete
}
