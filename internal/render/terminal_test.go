package render

import (
	"fmt"
	"os"
	"smarthealth/internal/health"
	"smarthealth/internal/smartctl"
	"strings"
	"testing"
)

func TestTerminal(t *testing.T) {
	for _, name := range []string{"nvme", "failing"} {
		b, err := os.ReadFile("../../testdata/fixtures/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		o, err := smartctl.Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		r := health.Analyze(smartctl.Result{Data: o, Device: smartctl.Device{Path: "/dev/sda"}}, health.DefaultPolicy())
		var buf strings.Builder
		for _, width := range []int{8, 24, 40, 71, 72, 80, 100, 120} {
			for _, summary := range []bool{false, true} {
				buf.Reset()
				term := Terminal{Out: &buf, Width: width, Summary: summary}
				term.Print([]health.Report{r})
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
				term.Print([]health.Report{r})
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
