package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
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
Text defaults to °F for US locales and °C elsewhere. JSON always uses °C.

      --from-file FILE    Analyze saved smartctl JSON offline (- for stdin)
      --since FILE        Average daily SSD writes since an earlier capture
  -d, --device-type TYPE  Override smartctl type for explicit devices
  -s, --summary           One compact overview
  -w, --warnings-only     Only problematic attributes
  -a, --all               Include supplementary and vendor attributes
      --json              Versioned JSON with all measured attributes
      --markdown          GitHub Markdown report or summary table
      --redact            Replace device paths with labels and hide models
      --celsius           Force °C for text reports
      --fahrenheit        Force °F for text reports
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

type reportOptions struct {
	render.Terminal
	json, markdown, redact bool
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

func localeUsesFahrenheit() bool {
	// The first nonempty locale wins, even if it is C or unrecognized.
	locale := cmp.Or(os.Getenv("LC_ALL"), os.Getenv("LC_MEASUREMENT"), os.Getenv("LANG"))
	// Match the US territory in language_TERRITORY[.codeset][@modifier].
	if i := strings.IndexAny(locale, ".@"); i >= 0 {
		locale = locale[:i]
	}
	sep := strings.IndexAny(locale, "_-")
	if sep != 2 && sep != 3 {
		return false
	}
	for _, c := range locale[:sep] {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return strings.EqualFold(locale[sep+1:], "US")
}

func (a App) Run(ctx context.Context, args []string) int {
	if len(args) > 0 && args[0] == "completion" {
		return a.completion(args[1:])
	}
	t := reportOptions{Terminal: a.Terminal}
	flags := flag.NewFlagSet("smarthealth", flag.ContinueOnError)
	// The flag package includes rejected values (possibly filenames) in
	// its diagnostics. Wait until we know whether to publish those values.
	var parseErr strings.Builder
	flags.SetOutput(&parseErr)
	flags.Usage = func() { fmt.Fprint(&parseErr, usage) }
	var kind, fromFile, since string
	var noColor, help, version, kindSet bool
	var celsius, fahrenheit bool
	for key, target := range map[string]*bool{
		"s": &t.Summary, "summary": &t.Summary,
		"w": &t.Warnings, "warnings-only": &t.Warnings,
		"a": &t.All, "all": &t.All,
		"json": &t.json, "markdown": &t.markdown,
		"redact": &t.redact, "no-color": &noColor,
		"celsius": &celsius, "fahrenheit": &fahrenheit,
		"version": &version, "v": &version,
		"help": &help, "h": &help,
	} {
		flags.BoolVar(target, key, false, "")
	}
	flags.Func("from-file", "", captureFlag(&fromFile))
	flags.Func("since", "", captureFlag(&since))
	setKind := func(value string) error {
		kind, kindSet = value, true
		return nil
	}
	flags.Func("d", "", setKind)
	flags.Func("device-type", "", setKind)
	flags.DurationVar(&a.Client.Timeout, "timeout", 30*time.Second, "")
	if flags.Parse(args) != nil {
		if t.redact || slices.Contains(args, "--redact") {
			fmt.Fprintln(a.Err, "Invalid arguments. Run smarthealth --help for usage.")
		} else {
			fmt.Fprint(a.Err, parseErr.String())
		}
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
	if celsius && fahrenheit {
		fmt.Fprintln(a.Err, "Use only one of --celsius and --fahrenheit.")
		return 4
	}
	if t.json && t.markdown {
		fmt.Fprintln(a.Err, "Use only one of --json and --markdown.")
		return 4
	}
	if fromFile != "" && (flags.NArg() != 0 || kindSet) {
		fmt.Fprintln(a.Err, "Use --from-file without device paths or -d/--device-type.")
		return 4
	}
	if since != "" && (fromFile == "" && flags.NArg() != 1 || t.Summary || t.Warnings) {
		fmt.Fprintln(a.Err, "Use --since with --from-file or one live device, without --summary or --warnings-only.")
		return 4
	}
	if fromFile == "-" && since == "-" {
		fmt.Fprintln(a.Err, "Only one capture can use stdin.")
		return 4
	}
	if a.Client.Timeout <= 0 || kindSet && flags.NArg() == 0 || t.Summary && (t.json || t.Warnings || t.All) {
		fmt.Fprintln(a.Err, "Use a positive timeout, supply paths with -d, and use --summary separately from output filters or JSON.")
		return 4
	}
	t.Color = t.Color && !noColor
	t.Fahrenheit = fahrenheit || !celsius && localeUsesFahrenheit()
	var devices []smartctl.Device
	for _, path := range flags.Args() {
		if !strings.HasPrefix(path, "/dev/") {
			fmt.Fprintln(a.Err, "Expected /dev/ paths after options.")
			return 4
		}
		devices = append(devices, smartctl.Device{Path: path, Type: kind})
	}
	saved, previous, err := a.readCaptures(ctx, fromFile, since, t.redact)
	if err != nil {
		if ctx.Err() != nil {
			return a.report(t, []health.Report{}, ctx.Err())
		}
		fmt.Fprintln(a.Err, render.Sanitize(err.Error()))
		return 4
	}
	analyze := func(current smartctl.Result) health.Report {
		if since == "" {
			return health.Analyze(current, health.DefaultPolicy())
		}
		r, err := health.AnalyzeSince(current, previous, health.DefaultPolicy())
		if err != nil {
			fmt.Fprintf(a.Err, "Daily writes unavailable (%v).\n", err)
		}
		return r
	}
	if fromFile != "" {
		return a.report(t, []health.Report{analyze(saved)}, nil)
	}
	// ATA Device Statistics only supply informational host I/O totals.
	a.Client.SkipATAStatistics = t.Summary || t.Warnings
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
		reports = append(reports, analyze(a.Client.Read(ctx, d)))
	}
	return a.report(t, reports, scanErr)
}

func (a App) report(t reportOptions, reports []health.Report, scanErr error) int {
	out := output{Schema: 1, Version: a.Version, Devices: reports}
	if scanErr != nil {
		out.ScanError = scanErr.Error()
	}
	if t.redact {
		out.redact()
		t.OmitModelColumn = true
	}
	code := 0
	rank := [...]int{0, 2, 3, 1}
	for i := range out.Devices {
		r := &out.Devices[i]
		if rank[r.Code()] > rank[code] {
			code = r.Code()
		}
		if t.json && t.Warnings {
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
		if code == 0 {
			code = 3
		}
		if !t.json {
			fmt.Fprintln(a.Err, out.ScanError)
		}
	}
	if t.json {
		enc := json.NewEncoder(t.Out)
		enc.SetIndent("", "  ")
		return a.outputStatus(code, enc.Encode(out))
	}
	if t.markdown {
		return a.outputStatus(code, t.PrintMarkdown(out.Devices, out.ScanError))
	}
	return a.outputStatus(code, t.Print(out.Devices))
}
