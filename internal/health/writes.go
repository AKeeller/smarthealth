package health

import (
	"errors"
	"fmt"
	"math/big"
	"strings"

	"smarthealth/internal/smartctl"
)

// Keep the original counter source alongside the converted byte count. Two
// counters with the same display unit need not have the same starting point.
type writeCounter struct {
	bytes  *big.Int
	source string
}

// AnalyzeSince grades the current snapshot alone. If a daily write rate
// cannot be established, the caller still gets the complete current report.
func AnalyzeSince(current, previous smartctl.Result, p Policy) (Report, error) {
	r := Analyze(current, p)
	older := Analyze(previous, p)
	a, b := current.Data, previous.Data
	switch {
	case !r.SSD || !older.SSD:
		return r, errors.New("both captures must identify an SSD")
	case r.Protocol != older.Protocol || strings.TrimSpace(r.Model) == "" || r.Model != older.Model || !sameDrive(a, b):
		return r, errors.New("cannot match both captures to the same drive")
	case r.Capacity != nil && older.Capacity != nil && *r.Capacity != *older.Capacity:
		return r, errors.New("reported drive capacity changed")
	case r.Protocol == "NVMe" && !sameNamespace(a, b):
		return r, errors.New("NVMe write counters cover different or ambiguous namespaces")
	case r.writes.bytes == nil || older.writes.bytes == nil:
		return r, errors.New("both captures need a verified host write total")
	case r.writes.source != older.writes.source:
		return r, errors.New("host write counter source changed")
	}
	if r.Protocol == "ATA" {
		size, _ := a.Int("logical_block_size")
		oldSize, _ := b.Int("logical_block_size")
		if size != oldSize {
			return r, errors.New("logical sector size changed")
		}
	}
	end, _ := a.Child("local_time").Int("time_t")
	start, _ := b.Child("local_time").Int("time_t")
	if start <= 0 || end <= start {
		return r, errors.New("need valid capture timestamps in increasing order")
	}
	delta := new(big.Int).Sub(r.writes.bytes, older.writes.bytes)
	if delta.Sign() < 0 {
		return r, errors.New("host write counter decreased")
	}
	// Subtract before scaling and round once to the nearest byte per day.
	seconds := end - start
	delta.Mul(delta, big.NewInt(86400))
	delta.Add(delta, big.NewInt(seconds/2))
	delta.Quo(delta, big.NewInt(seconds))
	r.add("daily_writes", "Daily writes", "usage", delta, "bytes/day", Info, writeInterval(seconds))
	return r, nil
}

func writeInterval(seconds int64) string {
	switch {
	case seconds >= 2*86400:
		return fmt.Sprintf("Average over %.1f days", float64(seconds)/86400)
	case seconds >= 3600:
		return fmt.Sprintf("Average over %.1f h", float64(seconds)/3600)
	default:
		return fmt.Sprintf("Average over %d s", seconds)
	}
}

// Identifiers are compared only here. Never copy them into the report or
// diagnostics. Device paths may be reassigned between captures.
func sameDrive(a, b smartctl.Object) bool {
	s, other := strings.TrimSpace(a.Text("serial_number")), strings.TrimSpace(b.Text("serial_number"))
	if s != "" && other != "" && s != other {
		return false
	}
	wwn, otherWWN := a.Child("wwn"), b.Child("wwn")
	if wwn != nil && otherWWN != nil {
		for _, k := range []string{"naa", "oui", "id"} {
			v, ok := wwn.Int(k)
			w, found := otherWWN.Int(k)
			if !ok || !found || v <= 0 || v != w {
				return false
			}
		}
		return true
	}
	if s != other {
		return false
	}
	serial := strings.Trim(strings.ToLower(s), "<>[](){} ")
	switch serial {
	case "", "unknown", "none", "n/a", "not available", "redacted", "removed", "masked", "hidden":
		return false
	}
	return strings.Trim(serial, "0xf*- ") != ""
}

func sameNamespace(a, b smartctl.Object) bool {
	const key = "nvme_smart_health_information_log"
	current, previous := a.Child(key), b.Child(key)
	_, hasID := current["nsid"]
	_, hadID := previous["nsid"]
	if hasID || hadID {
		id, ok := current.Int("nsid")
		other, found := previous.Int("nsid")
		return ok && found && id == other && (id == -1 || id > 0 && id < (1<<32)-1)
	}
	id, ok := legacyNamespace(a)
	other, found := legacyNamespace(b)
	return ok && found && id == other
}

// Older logs omit nsid. Zero means no namespace was specified. An explicit
// list must identify exactly one namespace, with no skipped invalid entries.
func legacyNamespace(o smartctl.Object) (int64, bool) {
	if _, present := o["nvme_number_of_namespaces"]; present {
		if count, ok := o.Int("nvme_number_of_namespaces"); !ok || count != 1 {
			return 0, false
		}
	}
	raw, present := o["nvme_namespaces"]
	if !present {
		return 0, true
	}
	entries, _ := raw.([]any)
	if len(entries) != 1 {
		return 0, false
	}
	fields, _ := entries[0].(map[string]any)
	id, ok := smartctl.Object(fields).Int("id")
	return id, ok && id > 0 && id < (1<<32)-1
}
