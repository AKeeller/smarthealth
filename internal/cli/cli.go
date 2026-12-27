package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"smarthealth/internal/health"
	"smarthealth/internal/render"
	"smarthealth/internal/smartctl"
)

const usage = `Usage: smarthealth [options] [/dev/device ...]
       smarthealth --from-file FILE [options]
       smarthealth completion {bash|zsh|fish}

Use completion to print a shell script.
Read SMART data once. With no input, discover devices using smartctl.

      --from-file FILE    Analyze saved smartctl JSON offline (- for stdin)
  -d, --device-type TYPE  Override smartctl type for explicit devices
  -s, --summary           One compact overview
  -w, --warnings-only     Only problematic attributes
  -a, --all               Include supplementary and vendor attributes
      --json              Versioned JSON with all measured attributes
      --fahrenheit        Use °F for text reports (JSON stays in °C)
      --no-color          Disable terminal colors
      --timeout DURATION  Per-command timeout (default 30s)
  -h, --help              Show this help
  -v, --version           Show build details
`

type App struct {
	Terminal               render.Terminal
	In                     io.Reader
	Err                    io.Writer
	Client                 smartctl.Client
	Version, Commit, Built string
}
type output struct {
	Schema    int             `json:"schema_version"`
	Version   string          `json:"version"`
	Devices   []health.Report `json:"devices"`
	ScanError string          `json:"scan_error,omitempty"`
}

func (a App) outputStatus(code int, err error) int {
	if err != nil {
		fmt.Fprintln(a.Err, err)
		return 4
	}
	return code
}

func (a App) Run(ctx context.Context, args []string) int {
	if len(args) > 0 && args[0] == "completion" {
		return a.completion(args[1:])
	}
	t := a.Terminal
	flags := flag.NewFlagSet("smarthealth", flag.ContinueOnError)
	flags.SetOutput(a.Err)
	flags.Usage = func() { fmt.Fprint(a.Err, usage) }
	var kind, fromFile string
	var machine, noColor, help, version bool
	for key, target := range map[string]*bool{
		"s": &t.Summary, "summary": &t.Summary,
		"w": &t.Warnings, "warnings-only": &t.Warnings,
		"a": &t.All, "all": &t.All,
		"json": &machine, "fahrenheit": &t.Fahrenheit, "no-color": &noColor,
		"version": &version, "v": &version,
		"help": &help, "h": &help,
	} {
		flags.BoolVar(target, key, false, "")
	}
	flags.Func("from-file", "", captureFlag(&fromFile))
	flags.StringVar(&kind, "d", "", "")
	flags.StringVar(&kind, "device-type", "", "")
	flags.DurationVar(&a.Client.Timeout, "timeout", 30*time.Second, "")
	if flags.Parse(args) != nil {
		return 4
	}
	if help {
		_, err := fmt.Fprint(t.Out, usage)
		return a.outputStatus(0, err)
	}
	if version {
		_, err := fmt.Fprintf(t.Out, "smarthealth %s (commit %s, built %s)\n", a.Version, a.Commit, a.Built)
		return a.outputStatus(0, err)
	}
	if fromFile != "" && (flags.NArg() != 0 || kind != "") {
		fmt.Fprintln(a.Err, "Use --from-file without device paths or -d/--device-type.")
		return 4
	}
	if a.Client.Timeout <= 0 || kind != "" && flags.NArg() == 0 || t.Summary && (machine || t.Warnings || t.All) {
		fmt.Fprintln(a.Err, "Use a positive timeout, supply paths with -d, and use --summary separately from output filters or JSON.")
		return 4
	}
	t.Color = t.Color && !noColor
	if fromFile != "" {
		saved, err := a.readCapture(ctx, fromFile)
		if err != nil {
			if ctx.Err() != nil {
				return a.report(t, machine, []health.Report{}, ctx.Err())
			}
			fmt.Fprintln(a.Err, "--from-file:", render.Sanitize(err.Error()))
			return 4
		}
		r := health.Analyze(saved, health.DefaultPolicy())
		return a.report(t, machine, []health.Report{r}, nil)
	}
	// ATA Device Statistics only supply informational host I/O totals.
	a.Client.SkipATAStatistics = t.Summary || t.Warnings
	var devices []smartctl.Device
	for _, path := range flags.Args() {
		if !strings.HasPrefix(path, "/dev/") {
			fmt.Fprintln(a.Err, "Expected /dev/ paths after options.")
			return 4
		}
		devices = append(devices, smartctl.Device{Path: path, Type: kind})
	}
	var scanErr error
	if len(devices) == 0 {
		devices, scanErr = a.Client.Scan(ctx)
	}
	reports := make([]health.Report, 0, len(devices))
	for i, d := range devices {
		if err := ctx.Err(); err != nil {
			scanErr = errors.Join(scanErr, fmt.Errorf("inspected %d of %d devices: %w", i, len(devices), err))
			break
		}
		reports = append(reports, health.Analyze(a.Client.Read(ctx, d), health.DefaultPolicy()))
	}
	return a.report(t, machine, reports, scanErr)
}

func (a App) report(t render.Terminal, machine bool, reports []health.Report, scanErr error) int {
	out := output{Schema: 1, Version: a.Version, Devices: reports}
	code := 0
	rank := [...]int{0, 2, 3, 1}
	for i := range reports {
		r := &reports[i]
		if rank[r.Code()] > rank[code] {
			code = r.Code()
		}
		if machine && t.Warnings {
			filtered := []health.Attribute{}
			for _, attr := range r.Attributes {
				if attr.Problem() {
					filtered = append(filtered, attr)
				}
			}
			r.Attributes = filtered
		}
		if t.Summary && r.Diagnostics != health.Complete {
			fmt.Fprintf(a.Err, "%s has incomplete diagnostics; run without --summary for details.\n", render.Sanitize(r.Device))
		}
	}
	if scanErr != nil {
		out.ScanError = scanErr.Error()
		if code == 0 {
			code = 3
		}
		if !machine {
			fmt.Fprintln(a.Err, scanErr)
		}
	}
	if machine {
		enc := json.NewEncoder(t.Out)
		enc.SetIndent("", "  ")
		return a.outputStatus(code, enc.Encode(out))
	}
	return a.outputStatus(code, t.Print(out.Devices))
}
