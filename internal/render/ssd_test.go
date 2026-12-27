package render

import (
	"fmt"
	"math"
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

func TestHostCommandCounts(t *testing.T) {
	r := fixtureReport(t, "nvme")
	for _, tc := range []struct {
		width                 int
		reads, writes         uint64
		wantReads, wantWrites string
	}{
		{72, 1_391_514_712, 1_653_483_304, "1,391,514,712", "1,653,483,304"},
		{72, 10_000_000_000, 100_000_000_000, "10,000,000,000", "100,000,000,000"},
		{80, 999_999_999_999, 1_000_000_000_000, "999,999,999,999", "1,000,000,000,000"},
		{120, 1_391_514_712, math.MaxUint64, "1,391,514,712", "18,446,744,073,709,551,615"},
	} {
		for i, a := range r.Attributes {
			switch a.ID {
			case "host_reads":
				r.Attributes[i].Value = tc.reads
			case "host_writes":
				r.Attributes[i].Value = tc.writes
			}
		}
		var out strings.Builder
		term := Terminal{Out: &out, Width: tc.width, All: true}
		if err := term.Print([]health.Report{r}); err != nil {
			t.Fatal(err)
		}
		got := out.String()
		var reads, writes string
		for line := range strings.SplitSeq(got, "\n") {
			if len([]rune(line)) > tc.width {
				t.Fatalf("width %d exceeded by %q", tc.width, line)
			}
			if strings.HasPrefix(line, "Host read commands") {
				reads = line
			}
			if strings.HasPrefix(line, "Host write commands") {
				writes = line
			}
		}
		if !strings.Contains(reads, tc.wantReads) || !strings.Contains(writes, tc.wantWrites) {
			t.Errorf("expected intact counts at width %d\n%s\n%s", tc.width, reads, writes)
		}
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
