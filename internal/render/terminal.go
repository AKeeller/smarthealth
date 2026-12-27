// Package render formats interpreted reports without changing assessments.
package render

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"smarthealth/internal/health"
)

type Terminal struct {
	Out                           io.Writer
	Width                         int
	Color, All, Warnings, Summary bool
	Fahrenheit                    bool
	OmitModelColumn               bool
}

func (t Terminal) paint(s string) string {
	if t.Color {
		if code := map[string]string{"GOOD": "32", "WARNING": "33", "CRITICAL": "1;31", "INFO": "36", "UNKNOWN": "90"}[s]; code != "" {
			return "\033[" + code + "m" + s + "\033[0m"
		}
	}
	return s
}

// Sanitize replaces control characters and unsupported glyphs in terminal text.
func Sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		// Keep externally supplied text within a predictable cell budget.
		if r > 127 && !strings.ContainsRune("°—·•█░─", r) {
			return '?'
		}
		return r
	}, s)
}
func wrap(s string, width int) []string {
	s = strings.Trim(Sanitize(s), " ")
	// Most cells already fit and have no whitespace to collapse.
	if utf8.RuneCountInString(s) <= width && !strings.Contains(s, "  ") {
		return []string{s}
	}
	var lines []string
	var line []rune
	for word := range strings.FieldsSeq(s) {
		w := []rune(word)
		if len(line) > 0 && len(line)+1+len(w) > width {
			lines = append(lines, string(line))
			line = nil
		}
		for len(w) > width {
			lines = append(lines, string(w[:width]))
			w = w[width:]
		}
		if len(line) > 0 {
			line = append(line, ' ')
		}
		line = append(line, w...)
	}
	return append(lines, string(line))
}
func (t Terminal) line(s string) {
	for _, l := range wrap(s, t.Width) {
		fmt.Fprintln(t.Out, t.paint(l))
	}
}

// Wrap before coloring, so escape sequences never affect alignment.
func (t Terminal) row(widths []int, cells ...string) {
	cols := make([][]string, len(cells))
	height := 1
	for i, s := range cells {
		cols[i] = wrap(s, widths[i])
		height = max(height, len(cols[i]))
	}
	for j := range height {
		// Defer padding until the next nonempty cell to avoid trailing spaces.
		start, end := 0, 0
		for i, col := range cols {
			if j < len(col) && col[j] != "" {
				io.WriteString(t.Out, strings.Repeat(" ", start-end))
				io.WriteString(t.Out, t.paint(col[j]))
				end = start + utf8.RuneCountInString(col[j])
			}
			start += widths[i] + 2
		}
		io.WriteString(t.Out, "\n")
	}
}
func bytes(n float64) string {
	for _, u := range []string{"B", "kB", "MB", "GB", "TB", "PB", "EB", "ZB", "YB"} {
		if n < 1000 || u == "YB" {
			return fmt.Sprintf("%.1f %s", n, u)
		}
		n /= 1000
	}
	return ""
}

func (t Terminal) temperature(c int64) string {
	if t.Fahrenheit {
		f := math.Round(float64(c)*9/5 + 32)
		return strconv.FormatInt(int64(f), 10) + "°F"
	}
	return strconv.FormatInt(c, 10) + "°C"
}

func (t Terminal) value(a health.Attribute) string {
	if a.Value == nil {
		return "—"
	}
	s := fmt.Sprint(a.Value)
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return s
	}
	switch a.Unit {
	case "bytes":
		return bytes(n)
	case "bytes/day":
		return bytes(n) + "/day"
	case "mask":
		return fmt.Sprintf("0x%02X", int(n))
	case "min":
		if n >= 60 {
			return fmt.Sprintf("%.1f h", n/60)
		}
		return s + " min"
	case "°C":
		return t.temperature(int64(n))
	case "%":
		return s + a.Unit
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if a.Unit == "h" {
		return s + " h"
	}
	return s
}
func (t Terminal) metrics(r health.Report) (capacity, temp, wear string) {
	capacity, temp, wear = "—", "—", "—"
	if r.Capacity != nil {
		capacity = bytes(float64(*r.Capacity))
	}
	if r.Temperature != nil {
		temp = t.temperature(*r.Temperature)
	}
	if r.Remaining != nil {
		wear = fmt.Sprintf("%d%%", *r.Remaining)
	}
	return
}
func (t Terminal) summaryRow(cells ...string) {
	if t.OmitModelColumn {
		t.row([]int{12, 9, 6, 6, 8, 4}, slices.Delete(cells, 1, 2)...)
		return
	}
	t.row([]int{12, t.Width - 57, 9, 6, 6, 8, 4}, cells...)
}

func (t Terminal) Print(reports []health.Report) error {
	// Buffer the many short lines. Flush also reports earlier write failures.
	out := bufio.NewWriter(t.Out)
	t.Out = out
	if t.Width <= 0 {
		t.Width = 100
	}
	t.Width = min(t.Width, 120)
	compact := t.Width < 72
	if t.Summary && !compact {
		t.summaryRow("DEVICE", "MODEL", "CAPACITY", "TEMP", "LEFT", "HEALTH", "DATA")
	}
	for i, r := range reports {
		if i > 0 && (!t.Summary || compact) {
			fmt.Fprintln(t.Out)
		}
		cap, temp, wear := t.metrics(r)
		if t.Summary && !compact {
			coverage := map[string]string{health.Complete: "FULL", health.Partial: "PART", health.Unavailable: "NONE"}[r.Diagnostics]
			t.summaryRow(r.Device, r.Model, cap, temp, wear, r.Health, coverage)
			continue
		}
		title := r.Device
		if r.Model != "" {
			title += " · " + r.Model
		}
		if r.Capacity != nil {
			title += " · " + cap
		}
		t.line(title)
		if !t.Summary {
			fmt.Fprintln(t.Out, strings.Repeat("─", t.Width))
		}
		if t.Width >= 24 {
			w := []int{11, t.Width - 13}
			t.row(w, "Health", r.Health)
			t.row(w, "Diagnostics", r.Diagnostics)
			if r.Temperature != nil {
				t.row(w, "Temperature", temp)
			}
			if r.Remaining != nil {
				if t.Width >= 40 {
					n := int(*r.Remaining) / 5
					wear += " " + strings.Repeat("█", n) + strings.Repeat("░", 20-n)
				}
				t.row(w, "Endurance", wear)
			}
		} else {
			t.line(r.Health)
			t.line(r.Diagnostics)
			t.line(temp + " " + wear)
		}
		if t.Summary {
			continue
		}
		fmt.Fprintln(t.Out)
		r.Attributes = displayAttributes(&r)
		var table attributeTable
		if !compact {
			table = t.layoutAttributes(&r)
			t.row(table.widths, "ATTRIBUTE", "VALUE", "STATUS", "INTERPRETATION")
		}
		count := t.attributeRows(&r, table, false)
		if r.SSD && !t.Warnings {
			count += t.attributeRows(&r, table, true)
		}
		if count == 0 {
			t.line("No matching findings.")
		}
		if len(r.Recommendations) > 0 {
			fmt.Fprintln(t.Out)
			t.line("Recommendations")
			for _, s := range r.Recommendations {
				t.line("• " + s)
			}
		}
	}
	return out.Flush()
}

// ATA power counters can come from different places in the capture.
// Keep them together after the other measurements without changing the
// caller's report. Order rows before measuring their values.
func displayAttributes(r *health.Report) []health.Attribute {
	attrs := r.Attributes
	if r.Protocol != "ATA" {
		return attrs
	}
	rank := func(id string) int {
		switch id {
		case "power_on_hours":
			return 1
		case "power_cycles":
			return 2
		}
		return 0
	}
	compare := func(a, b health.Attribute) int { return rank(a.ID) - rank(b.ID) }
	if !slices.IsSortedFunc(attrs, compare) {
		attrs = slices.Clone(attrs)
		slices.SortStableFunc(attrs, compare)
	}
	return attrs
}

func (t Terminal) visible(a health.Attribute) bool {
	return a.Problem() || !t.Warnings && (!a.Detail || t.All)
}

type attributeTable struct {
	widths []int
	values []string // Formatted values indexed by position in Report.Attributes.
}

// Both sections share a layout. Give long values unused name padding first,
// then borrow from the interpretation. Leave room for short explanations
// such as "Lifetime write commands".
func (t Terminal) layoutAttributes(r *health.Report) attributeTable {
	const defaultName, defaultValue, status, gaps = 22, 12, 8, 3 * 2
	const minInterpretation = 23
	values := make([]string, len(r.Attributes))
	longestName := len("SSD STATISTICS")
	for i, a := range r.Attributes {
		if t.visible(a) {
			values[i] = t.value(a)
			longestName = max(longestName, utf8.RuneCountInString(a.Name))
		}
	}
	// A value too wide for all four columns gets its own line. It should
	// not squeeze the interpretation on every other row.
	available := t.Width - status - gaps
	nameWidth := min(defaultName, longestName)
	maxValue := available - nameWidth - minInterpretation
	valueWidth := defaultValue
	for _, s := range values {
		if n := utf8.RuneCountInString(s); n <= maxValue {
			valueWidth = max(valueWidth, n)
		}
	}
	nameWidth = max(nameWidth, defaultName+defaultValue-valueWidth)
	return attributeTable{
		widths: []int{nameWidth, valueWidth, status, available - nameWidth - valueWidth},
		values: values,
	}
}

func (t Terminal) attributeRow(widths []int, name, value, status, msg string) {
	if n := utf8.RuneCountInString(value); n > widths[1] {
		// Let the value span the remaining columns and keep its status
		// and interpretation aligned beneath their usual headings.
		w := min(widths[0], max(utf8.RuneCountInString(name), t.Width-2-n))
		t.row([]int{w, t.Width - w - 2}, name, value)
		t.row(widths, "", "", status, msg)
		return
	}
	t.row(widths, name, value, status, msg)
}

// Text and Markdown use the same filters and group SSD statistics separately.
// Warnings-only keeps all problems in one list.
func (t Terminal) showAttribute(r *health.Report, a health.Attribute, statistics bool) bool {
	if !t.visible(a) {
		return false
	}
	inStats := r.SSD && !t.Warnings && (a.Category == "endurance" || a.Category == "usage" ||
		a.ID == "power_cycles" || strings.HasPrefix(a.ID, "temperature_sensor_"))
	return statistics == inStats
}

func (t Terminal) interpretation(r *health.Report, a health.Attribute) string {
	if t.Fahrenheit && a.ID == "temperature" && r.Temperature != nil {
		return r.ThermalLimit.Describe(t.temperature(r.ThermalLimit.Celsius))
	}
	if a.Unit == "h" {
		n, _ := strconv.ParseFloat(fmt.Sprint(a.Value), 64)
		switch {
		case n >= 8766:
			return fmt.Sprintf("%.1f years of operation", n/8766)
		case n >= 24:
			return fmt.Sprintf("%.1f days of operation", n/24)
		default:
			return "Lifetime operation"
		}
	}
	return a.Interpretation
}

func (t Terminal) attributeRows(r *health.Report, table attributeTable, statistics bool) int {
	compact := table.widths == nil
	count := 0
	for i, a := range r.Attributes {
		if !t.showAttribute(r, a, statistics) {
			continue
		}
		if statistics && count == 0 {
			if compact {
				t.line("SSD STATISTICS")
				fmt.Fprintln(t.Out)
			} else {
				fmt.Fprintln(t.Out)
				t.row(table.widths, "SSD STATISTICS", "VALUE", "STATUS", "INTERPRETATION")
			}
		}
		count++
		msg := t.interpretation(r, a)
		if !compact {
			t.attributeRow(table.widths, a.Name, table.values[i], a.Status, msg)
		} else {
			val := t.value(a)
			if t.Width < 24 {
				t.line(a.Name + " " + val)
				t.line(a.Status)
			} else if utf8.RuneCountInString(val) > t.Width-10 {
				t.row([]int{t.Width - 10, 8}, a.Name, a.Status)
				t.line(val)
			} else {
				t.row([]int{t.Width - 10, 8}, a.Name+" · "+val, a.Status)
			}
			t.line(msg)
			fmt.Fprintln(t.Out)
		}
	}
	return count
}
