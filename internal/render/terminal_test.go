package render

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"smarthealth/internal/health"
	"smarthealth/internal/smartctl"
)

func fixtureReport(t testing.TB, name string) health.Report {
	t.Helper()
	b, err := os.ReadFile("../../testdata/fixtures/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	o, err := smartctl.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	return health.Analyze(smartctl.Result{Data: o, Device: smartctl.Device{Path: "/dev/sda"}}, health.DefaultPolicy())
}

type writeCounter int

func (c *writeCounter) Write(p []byte) (int, error) {
	*c += 1
	return len(p), nil
}

func BenchmarkTerminal(b *testing.B) {
	reports := []health.Report{fixtureReport(b, "nvme")}
	for _, width := range []int{40, 80} {
		b.Run(fmt.Sprint(width), func(b *testing.B) {
			var calls writeCounter
			term := Terminal{Out: &calls, Width: width}
			b.ReportAllocs()
			for b.Loop() {
				if err := term.Print(reports); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(calls)/float64(b.N), "writes/op")
		})
	}
}

func TestWrap(t *testing.T) {
	for _, tc := range []struct {
		text  string
		width int
		want  []string
	}{
		{"  37°C  ", 4, []string{"37°C"}},
		{"a\tb  c\n", 12, []string{"a b c"}},
		{"a\x1b[31m界", 12, []string{"a [31m?"}},
		{"a ███░░ b", 3, []string{"a", "███", "░░", "b"}},
		{" ", 1, []string{""}},
	} {
		if got := wrap(tc.text, tc.width); !slices.Equal(got, tc.want) {
			t.Errorf("wrap(%q, %d) = %q, want %q", tc.text, tc.width, got, tc.want)
		}
	}
}

func TestTerminal(t *testing.T) {
	for _, name := range []string{"nvme", "failing"} {
		r := fixtureReport(t, name)
		var buf strings.Builder
		for _, width := range []int{8, 24, 40, 71, 72, 80, 100, 120} {
			for _, summary := range []bool{false, true} {
				buf.Reset()
				term := Terminal{Out: &buf, Width: width, Summary: summary}
				if err := term.Print([]health.Report{r}); err != nil {
					t.Fatal(err)
				}
				got := buf.String()
				for _, line := range strings.Split(got, "\n") {
					if len([]rune(line)) > width || strings.Contains(line, "\033") {
						t.Fatal(width, line)
					}
				}
				if !summary && (width == 80 || width == 40) {
					path := fmt.Sprintf("../../testdata/golden/%s-%d.txt", name, width)
					if os.Getenv("UPDATE_GOLDEN") == "1" {
						if err := os.WriteFile(path, []byte(got), 0644); err != nil {
							t.Fatal(err)
						}
					}
					want, err := os.ReadFile(path)
					if err != nil || string(want) != got {
						t.Error(path, err, got)
					}
				}
				buf.Reset()
				term.Color = true
				if err := term.Print([]health.Report{r}); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(buf.String(), "\033[") {
					t.Fatal("missing colors")
				}
			}
		}
	}
}

func TestShortLifetimes(t *testing.T) {
	for hours, expected := range map[int]string{0: "Lifetime operation", 225: "9.4 days", 17532: "2.0 years"} {
		var b strings.Builder
		term := Terminal{Out: &b, Width: 100}
		term.Print([]health.Report{{Attributes: []health.Attribute{{Name: "Power-on hours", Value: hours, Unit: "h", Status: health.Info}}}})
		if !strings.Contains(b.String(), expected) {
			t.Fatal(b.String())
		}
	}
}
