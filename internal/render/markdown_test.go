package render

import (
	"os"
	"strings"
	"testing"

	"smarthealth/internal/health"
)

func markdownReport(t *testing.T, term Terminal, reports []health.Report, scanError string) string {
	t.Helper()
	var out strings.Builder
	term.Out = &out
	if err := term.PrintMarkdown(reports, scanError); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestMarkdown(t *testing.T) {
	reports := []health.Report{fixtureReport(t, "nvme"), fixtureReport(t, "failing")}
	reports[0].Device = "/dev/nvme0"
	got := markdownReport(t, Terminal{Width: 8, Color: true}, reports, "")
	if strings.Contains(got, "\033") || got != markdownReport(t, Terminal{Width: 120}, reports, "") {
		t.Fatal("terminal settings affected Markdown", got)
	}
	const path = "../../testdata/golden/report.md"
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

func TestMarkdownModes(t *testing.T) {
	reports := []health.Report{fixtureReport(t, "rtl9210b")}
	summary := markdownReport(t, Terminal{Summary: true, Fahrenheit: true}, reports, "")
	if !strings.Contains(summary, "100°F") || strings.Contains(summary, "##") || strings.Contains(summary, "Attribute") {
		t.Error(summary)
	}
	all := markdownReport(t, Terminal{All: true, Fahrenheit: true}, reports, "")
	if !strings.Contains(all, "| Temperature sensor 1 | 120°F | INFO |") ||
		!strings.Contains(all, "Below advisory limit (158°F)") || strings.Contains(all, "°C") {
		t.Error(all)
	}
	warnings := markdownReport(t, Terminal{Warnings: true, All: true}, reports, "")
	if !strings.Contains(warnings, "| Unsafe shutdowns | 11 | ADVISORY |") ||
		strings.Contains(warnings, "SSD statistics") || strings.Contains(warnings, "SMART health") {
		t.Error(warnings)
	}
	clean := markdownReport(t, Terminal{Warnings: true}, []health.Report{fixtureReport(t, "870-qvo")}, "")
	if !strings.Contains(clean, "No matching findings.") || strings.Contains(clean, "Attribute") {
		t.Error(clean)
	}
	empty := markdownReport(t, Terminal{}, nil, "scan failed")
	if !strings.Contains(empty, "scan failed") || !strings.Contains(empty, "No devices inspected.") || strings.Contains(empty, "|") {
		t.Error(empty)
	}
}

func TestMarkdownEscapesExternalText(t *testing.T) {
	r := health.Report{
		Device: "/dev/a|\n# fake", Model: "SSD <b> & café \x1b",
		Health: health.Unknown, Diagnostics: health.Partial,
		Attributes: []health.Attribute{{
			Name: "a\\|b", Value: "\x60value\x60", Status: health.Unknown,
			Interpretation: "![image](https://example.org)\r\n| @name | www.example.org user@example.org",
		}},
		Recommendations: []string{"- [x] **fake**"},
	}
	got := markdownReport(t, Terminal{}, []health.Report{r}, "failure\n# injected")
	for _, want := range []string{
		"## /dev/a\\| \\# fake", "SSD &lt;b&gt; &amp; café", "a&#92;\\|b", "&#96;value&#96;",
		"!\\[image\\](https\\://example.org)", "\\@name", "www\\.example.org", "user\\@example.org",
		"\\[x\\] \\*\\*fake\\*\\*", "failure \\# injected",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.ContainsAny(got, "\033\r") || strings.Count(got, "\n#") != 2 {
		t.Fatal(got)
	}
}

func FuzzMarkdownText(f *testing.F) {
	f.Add("a\\|b\n# heading\r\n| extra | row |")
	f.Add("\x1b[31m<café> \x60code\x60 [link](https://example.org)")
	f.Add("SSD 870 QVO 8TB")
	f.Fuzz(func(t *testing.T, raw string) {
		got := markdownText(raw)
		if strings.ContainsAny(got, "\n\r\t\x00\x1b<>\x60") {
			t.Fatalf("unsafe cell %q", got)
		}
		// A backslash from a capture must not cancel the escape on a pipe.
		for i, r := range got {
			if r == '|' && (i == 0 || got[i-1] != '\\' || i >= 2 && got[i-2] == '\\') {
				t.Fatalf("unescaped table separator in %q", got)
			}
		}
	})
}
