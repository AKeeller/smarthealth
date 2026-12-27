package render

import (
	"bufio"
	"cmp"
	"fmt"
	"strings"
	"unicode"

	"smarthealth/internal/health"
)

// Values can come from saved captures. Keep them on one line and prevent
// table breaks, inline markup, HTML, and accidental issue or user references.
var markdownEscapes = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;", "\\", "&#92;", "|", "\\|",
	"\x60", "&#96;", "*", "\\*", "_", "\\_", "~", "\\~", "$", "&#36;",
	"[", "\\[", "]", "\\]", "@", "\\@", "#", "\\#",
	"://", "\\://", "www.", "www\\.", "WWW.", "WWW\\.",
)

func markdownText(s string) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
	return markdownEscapes.Replace(strings.TrimSpace(s))
}

// PrintMarkdown produces a standalone report independent of terminal size
// and color. The overview remains useful on its own with --summary.
func (t Terminal) PrintMarkdown(reports []health.Report, scanError string) error {
	out := bufio.NewWriter(t.Out)
	t.Out = out
	fmt.Fprintln(out, "# Disk health report")
	if scanError != "" {
		fmt.Fprintf(out, "\n**Incomplete scan** — %s\n", markdownText(scanError))
	}
	if len(reports) == 0 {
		fmt.Fprintln(out, "\nNo devices inspected.")
		return out.Flush()
	}

	overviewRow := func(cells ...string) {
		if t.OmitModelColumn {
			cells = cells[:len(cells)-1]
		}
		fmt.Fprintf(out, "| %s |\n", strings.Join(cells, " | "))
	}
	fmt.Fprintln(out)
	overviewRow("Device", "Health", "Diagnostics", "Temperature", "Endurance left", "Capacity", "Model")
	overviewRow("---", "---", "---", "---:", "---:", "---:", "---")
	for _, r := range reports {
		capacity, temp, wear := t.metrics(r)
		overviewRow(markdownText(r.Device), "**"+r.Health+"**", r.Diagnostics, temp, wear, capacity, cmp.Or(markdownText(r.Model), "—"))
	}
	if t.Summary {
		return out.Flush()
	}

	for _, r := range reports {
		r.Attributes = displayAttributes(&r)
		fmt.Fprintf(out, "\n## %s\n", markdownText(r.Device))
		count := t.markdownTable(&r, false)
		if r.SSD && !t.Warnings {
			count += t.markdownTable(&r, true)
		}
		if count == 0 {
			fmt.Fprintln(out, "\nNo matching findings.")
		}
		if len(r.Recommendations) > 0 {
			fmt.Fprintln(out, "\n### Recommendations")
			fmt.Fprintln(out)
			for _, advice := range r.Recommendations {
				fmt.Fprintln(out, "-", markdownText(advice))
			}
		}
	}
	return out.Flush()
}

func (t Terminal) markdownTable(r *health.Report, statistics bool) int {
	count := 0
	for _, a := range r.Attributes {
		if !t.showAttribute(r, a, statistics) {
			continue
		}
		if count == 0 {
			if statistics {
				fmt.Fprintln(t.Out, "\n### SSD statistics")
			}
			fmt.Fprintln(t.Out, "\n| Attribute | Value | Status | Interpretation |")
			fmt.Fprintln(t.Out, "| --- | ---: | --- | --- |")
		}
		status := a.Status
		if a.Advisory {
			status = "ADVISORY"
		}
		fmt.Fprintf(t.Out, "| %s | %s | %s | %s |\n",
			markdownText(a.Name), markdownText(t.value(a)), status, markdownText(t.interpretation(r, a)))
		count++
	}
	return count
}
