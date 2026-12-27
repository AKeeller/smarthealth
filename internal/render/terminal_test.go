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

func TestFahrenheit(t *testing.T) {
	for _, tc := range []struct {
		fixture, reading, limit string
	}{
		{"nvme", "99°F", "Below advisory limit (158°F)"},
		{"failing", "102°F", "Below advisory limit (122°F)"},
		{"realtek", "158°F", "At or above advisory warning limit (158°F)"},
	} {
		r := fixtureReport(t, tc.fixture)
		for _, width := range []int{40, 80} {
			for _, summary := range []bool{false, true} {
				var buf strings.Builder
				term := Terminal{Out: &buf, Width: width, Summary: summary, Fahrenheit: true}
				if err := term.Print([]health.Report{r}); err != nil {
					t.Fatal(err)
				}
				got := buf.String()
				for line := range strings.SplitSeq(got, "\n") {
					if len([]rune(line)) > width {
						t.Fatalf("width %d exceeded by %q", width, line)
					}
				}
				if strings.Contains(got, "°C") || !strings.Contains(got, tc.reading) {
					t.Fatal(got)
				}
				if !summary && (!strings.Contains(strings.Join(strings.Fields(got), " "), tc.limit) || strings.Count(got, "°F") != 3) {
					t.Fatal(got)
				}
			}
		}
	}
}

func TestFahrenheitRounding(t *testing.T) {
	term := Terminal{Fahrenheit: true}
	for c, want := range map[int64]string{-40: "-40°F", -19: "-2°F", -18: "0°F", 0: "32°F", 37: "99°F", 38: "100°F"} {
		if got := term.temperature(c); got != want {
			t.Errorf("%d°C displayed as %q, want %q", c, got, want)
		}
	}
}

func TestFahrenheitPreservesRawATATemperature(t *testing.T) {
	// ATA 194 in this capture packs current, minimum and maximum readings.
	reports := []health.Report{fixtureReport(t, "crc")}
	var buf strings.Builder
	term := Terminal{Out: &buf, Width: 40, All: true, Fahrenheit: true}
	for _, want := range []string{"79°F", "26°C"} {
		buf.Reset()
		if err := term.Print(reports); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(buf.String(), want) || !strings.Contains(buf.String(), "176,094,511,130") {
			t.Fatal(buf.String())
		}
		term.Fahrenheit = false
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
