// Package health interprets a single read-only snapshot, without doing I/O.
package health

import (
	"fmt"
	"slices"
	"strconv"

	"smarthealth/internal/smartctl"
)

const (
	Good        = "GOOD"
	Warning     = "WARNING"
	Critical    = "CRITICAL"
	Info        = "INFO"
	Unknown     = "UNKNOWN"
	Complete    = "COMPLETE"
	Partial     = "PARTIAL"
	Unavailable = "UNAVAILABLE"
	backup      = "Back up important data immediately."
	monitor     = "Compare media counters with a later snapshot."
	manual      = "Consider a manual extended self-test after securing your data."
)

type Policy struct {
	Moderate, High, Consumed                             int64
	DiskWarning, DiskCritical, NVMeWarning, NVMeCritical int64
}

func DefaultPolicy() Policy {
	return Policy{
		Moderate: 50, High: 80, Consumed: 100,
		DiskWarning: 50, DiskCritical: 60, NVMeWarning: 70, NVMeCritical: 85,
	}
}

type Attribute struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Category       string `json:"category"`
	Value          any    `json:"value"`
	Unit           string `json:"unit,omitempty"`
	Status         string `json:"status"`
	Interpretation string `json:"interpretation"`
	Advisory       bool   `json:"advisory,omitempty"`
	Detail         bool   `json:"-"`
}

// ThermalLimit keeps the selected threshold available for display in other units.
type ThermalLimit struct {
	Celsius int64
	label   string
}

func (l ThermalLimit) Describe(value string) string {
	return l.label + " (" + value + ")"
}

type Report struct {
	Device          string      `json:"device"`
	DeviceType      string      `json:"device_type,omitempty"`
	Protocol        string      `json:"protocol,omitempty"`
	Model           string      `json:"model,omitempty"`
	Capacity        *int64      `json:"capacity_bytes,omitempty"`
	Health          string      `json:"health"`
	Diagnostics     string      `json:"diagnostics"`
	Passed          *bool       `json:"smart_passed"`
	Temperature     *int64      `json:"temperature_celsius,omitempty"`
	Remaining       *int64      `json:"endurance_remaining_percent,omitempty"`
	Exit            int         `json:"smartctl_exit"`
	Attributes      []Attribute `json:"attributes"`
	Recommendations []string    `json:"recommendations"`

	SSD          bool         `json:"-"`
	ThermalLimit ThermalLimit `json:"-"`
	writes       writeCounter
}

func (a Attribute) Problem() bool { return a.Status != Good && a.Status != Info }

func (r *Report) advise(s string) {
	if s != "" && !slices.Contains(r.Recommendations, s) {
		r.Recommendations = append(r.Recommendations, s)
	}
}
func (r *Report) add(id, name, category string, value any, unit, status, msg string) {
	r.Attributes = append(r.Attributes, Attribute{
		ID: id, Name: name, Category: category, Value: value, Unit: unit, Status: status, Interpretation: msg,
	})
	if status == Critical || (status == Warning && r.Health != Critical) {
		r.Health = status
	}
}
func (r *Report) advisory(id, name, category string, value any, unit, msg string) {
	r.Attributes = append(r.Attributes, Attribute{
		ID: id, Name: name, Category: category, Value: value, Unit: unit, Status: Warning, Interpretation: msg, Advisory: true,
	})
}
func (r *Report) missing(id, name, msg string) {
	r.Diagnostics = Partial
	r.add(id, name, "diagnostics", nil, "", Unknown, msg)
}
func (r *Report) detail() { r.Attributes[len(r.Attributes)-1].Detail = true }

func (r *Report) flags() {
	for _, f := range []struct {
		bit               int
		name, status, msg string
	}{
		{4, "SMART command", Unknown, "Command or checksum failure; check bridge support"},
		{8, "Disk status", Critical, "smartctl reports disk failing"},
		{16, "Attribute threshold", Critical, "Prefailure threshold reached"},
		{32, "Threshold history", Warning, "Usage or past threshold violation"},
		{64, "Error history", Warning, "SMART log contains historical errors"},
		{128, "Test history", Warning, "Self-test error recorded"},
	} {
		if r.Exit&f.bit == 0 {
			continue
		}
		id := fmt.Sprintf("exit_bit_%d", f.bit)
		switch f.status {
		case Critical:
			r.add(id, f.name, "manufacturer", true, "", Critical, f.msg)
			r.advise(backup)
		case Warning:
			r.advisory(id, f.name, "diagnostics", true, "", f.msg)
			r.advise("Review the recorded SMART history for recent failures.")
		default:
			r.missing(id, f.name, f.msg)
		}
	}
}

func (r *Report) wear(used int64, p Policy) {
	r.Remaining = new(max(0, 100-used))
	const id = "percentage_used"
	const label = "Percentage used"
	switch {
	case used >= p.Consumed:
		r.add(id, label, "endurance", used, "%", Critical, "Estimated endurance consumed; failure timing unknown")
		r.advise("Verify backups and plan SSD replacement.")
	case used >= p.High:
		r.add(id, label, "endurance", used, "%", Warning, "High endurance wear")
		r.advise("Plan preventive SSD replacement.")
	case used >= p.Moderate:
		r.advisory(id, label, "endurance", used, "%", "Moderate endurance wear")
		r.advise("Monitor SSD endurance periodically.")
	default:
		r.add(id, label, "endurance", used, "%", Good, "Low estimated wear")
	}
}

func validTemperature(c int64) bool { return c >= -100 && c <= 200 }

func (r *Report) thermal(o smartctl.Object, p Policy) {
	t := o.Child("temperature")
	current, ok := t.Int("current")
	warn, crit := p.DiskWarning, p.DiskCritical
	bounds := o.Child("nvme_composite_temperature_threshold")
	if r.Protocol == "NVMe" {
		warn, crit = p.NVMeWarning, p.NVMeCritical
		if !ok {
			current, ok = o.Child("nvme_smart_health_information_log").Int("temperature")
		}
	}
	if !ok || !validTemperature(current) {
		r.missing("temperature", "Temperature", "No valid current reading")
		return
	}
	r.Temperature = &current
	ws, cs := "advisory", "advisory"
	for _, key := range []string{"drive_trip", "op_limit_max", "warning"} {
		src := t
		if key == "warning" {
			src = bounds
		}
		if n, ok := src.Int(key); ok && n > 0 && n < 200 {
			warn, ws = n, "device"
		}
	}
	if n, ok := t.Int("critical_limit_max"); ok && n > 0 {
		crit, cs = n, "device"
	}
	if n, ok := bounds.Int("critical"); ok && n > 0 {
		crit, cs = n, "device"
	}
	// A fallback critical temperature must not preempt a higher device warning.
	criticalApplies := cs == "device" || crit > warn
	var status string
	switch {
	case criticalApplies && current >= crit:
		status = Critical
		r.ThermalLimit = ThermalLimit{crit, "At or above " + cs + " critical limit"}
	case current >= warn:
		status = Warning
		r.ThermalLimit = ThermalLimit{warn, "At or above " + ws + " warning limit"}
	default:
		status = Good
		r.ThermalLimit = ThermalLimit{warn, "Below " + ws + " limit"}
	}
	msg := r.ThermalLimit.Describe(strconv.FormatInt(r.ThermalLimit.Celsius, 10) + "°C")
	r.add("temperature", "Temperature", "thermal", current, "°C", status, msg)
	if status != Good {
		r.advise("Check airflow and improve disk cooling.")
	}
}

func (r Report) Code() int {
	switch r.Health {
	case Critical:
		return 2
	case Warning:
		return 1
	case Good:
		if r.Diagnostics == Complete {
			return 0
		}
	}
	return 3
}
