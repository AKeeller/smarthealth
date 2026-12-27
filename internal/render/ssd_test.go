package render

import (
	"fmt"
	"strings"
	"testing"

	"smarthealth/internal/health"
)

func TestSSDStatistics(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []string
	}{
		{"nvme", []string{"Available spare", "Percentage used", "Data read", "Data written", "Power-on hours", "Temperature sensor 1"}},
		{"ssd", []string{"Wear Leveling Count", "Total LBAs Written", "Power-on hours"}},
		{"870-qvo", []string{"Data written", "202.3 TB"}},
		{"worn", []string{"SSD life left", "Kingston life index"}},
		{"hdd", nil}, {"sas", nil}, {"vendor", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := fixtureReport(t, tc.name)
			for _, width := range []int{40, 71, 72, 80, 120} {
				var out strings.Builder
				term := Terminal{Out: &out, Width: width, All: true}
				if err := term.Print([]health.Report{r}); err != nil {
					t.Fatal(err)
				}
				got := out.String()
				for line := range strings.SplitSeq(got, "\n") {
					if len([]rune(line)) > width {
						t.Fatalf("width %d exceeded by %q", width, line)
					}
				}
				_, stats, found := strings.Cut(got, "SSD STATISTICS")
				if found != (len(tc.rows) != 0) || strings.Contains(stats, "SSD STATISTICS") {
					t.Fatal(got)
				}
				for _, item := range tc.rows {
					if strings.Count(got, item) != 1 || !strings.Contains(stats, item) {
						t.Errorf("expected %q once in statistics at width %d\n%s", item, width, got)
					}
				}
				if tc.name == "870-qvo" && (strings.Contains(stats, "Data read") || strings.Contains(stats, "%")) {
					t.Fatal("inferred missing read or wear data", stats)
				}
			}
		})
	}
}

func TestSSDStatisticsFilters(t *testing.T) {
	for _, name := range []string{"worn", "realtek"} {
		r := fixtureReport(t, name)
		for _, summary := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/summary=%t", name, summary), func(t *testing.T) {
				var out strings.Builder
				term := Terminal{Out: &out, Width: 80, Summary: summary, Warnings: !summary}
				if err := term.Print([]health.Report{r}); err != nil {
					t.Fatal(err)
				}
				got := out.String()
				if strings.Contains(got, "SSD STATISTICS") || !strings.Contains(got, r.Health) {
					t.Fatal(got)
				}
				if !summary && (name == "worn" && !strings.Contains(got, "SSD life left") ||
					name == "realtek" && !strings.Contains(got, "103%")) {
					t.Fatal("wear finding lost", got)
				}
			})
		}
	}
}
