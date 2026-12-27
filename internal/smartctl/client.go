package smartctl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

type Device struct{ Path, Type string }
type Result struct {
	Device Device
	Data   Object
	Exit   int
	Err    error
}
type Client struct {
	Timeout           time.Duration
	Run               func(context.Context, ...string) ([]byte, int, error)
	SkipATAStatistics bool
}

func Execute(ctx context.Context, args ...string) ([]byte, int, error) {
	cmd := exec.CommandContext(ctx, "smartctl", args...)
	cmd.WaitDelay = time.Second
	data, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() >= 0 {
		return data, exit.ExitCode(), nil
	}
	if errors.Is(err, exec.ErrNotFound) {
		err = errors.New("smartctl missing from PATH; install smartmontools")
	}
	return data, 0, err
}

func (c Client) query(parent context.Context, args ...string) (Object, int, error) {
	ctx, cancel := context.WithTimeout(parent, c.Timeout)
	defer cancel()
	raw, status, err := c.Run(ctx, args...)
	if ctx.Err() != nil {
		return nil, 0, fmt.Errorf("smartctl: %w", ctx.Err())
	}
	if err != nil {
		return nil, 0, err
	}
	return decodeOutput(bytes.NewReader(raw), status)
}

// Saved captures have only the embedded exit mask. Live reads may also have
// process exit bits from a wrapper. Keep usable measurements in either case.
func decodeOutput(r io.Reader, status int) (Object, int, error) {
	data, err := decode(r)
	if code, ok := data.Child("smartctl").Int("exit_status"); ok && code >= 0 && code <= 255 {
		status |= int(code)
	}
	for _, m := range data.Child("smartctl").Rows("messages") {
		if strings.Contains(strings.ToLower(m.Text("string")), "permission denied") {
			return data, status, errors.New("permission denied; retry with elevated privileges (sudo)")
		}
	}
	switch {
	case status&1 != 0:
		return data, status, errors.New("smartctl rejected options; check device type and smartmontools version")
	case status&2 != 0:
		return data, status, errors.New("cannot open device; check permissions (sudo), connection and bridge type")
	}
	return data, status, err
}

// ParseCapture reads one device's smartctl JSON. Input errors are separate
// from recorded command failures, which belong to the result being assessed.
func ParseCapture(r io.Reader) (Result, error) {
	data, status, err := decodeOutput(r, 0)
	if data == nil {
		return Result{}, err
	}
	if _, ok := data["schema_version"]; ok {
		return Result{}, errors.New("this is a smarthealth report; supply a raw smartctl -a -j capture")
	}
	if _, ok := data["devices"]; ok {
		return Result{}, errors.New("expected a single smartctl -a -j device capture, got a scan listing")
	}
	if status == 0 && err == nil && !data.hasDeviceData() {
		return Result{}, errors.New("expected a smartctl -a -j device capture")
	}
	dev := data.Child("device")
	name := dev.Text("name")
	if strings.TrimSpace(name) == "" {
		name = "offline"
	}
	return Result{Device: Device{Path: name, Type: dev.Text("type")}, Data: data, Exit: status, Err: err}, nil
}

func (o Object) hasDeviceData() bool {
	// Require at least one field with the shape used by smartctl. A device
	// from a smarthealth report, for example, has a string path here.
	for _, key := range []string{
		"device", "smart_status", "smart_support", "temperature", "power_on_time",
		"ata_smart_attributes", "ata_smart_self_test_log", "ata_device_statistics", "ata_smart_error_log",
		"nvme_smart_health_information_log", "nvme_self_test_log",
		"scsi_error_counter_log", "scsi_self_test_0",
	} {
		if o.Child(key) != nil {
			return true
		}
	}
	_, support := o["smart_support"].(bool)
	_, cycles := o.Int("power_cycle_count")
	_, defects := o.Int("scsi_grown_defect_list")
	return support || cycles || defects || o.Text("model_name") != ""
}

func (c Client) Scan(ctx context.Context) ([]Device, error) {
	o, status, err := c.query(ctx, "--scan-open", "-j")
	// Rows skips non-objects, but a skipped device makes the scan incomplete.
	entries, _ := o["devices"].([]any)
	devices := make([]Device, 0, len(entries))
	for _, entry := range entries {
		fields, _ := entry.(map[string]any)
		d := Object(fields)
		if path := d.Text("name"); strings.HasPrefix(path, "/dev/") {
			devices = append(devices, Device{path, d.Text("type")})
		} else if err == nil {
			err = errors.New("invalid scan entry")
		}
	}
	if err == nil && status != 0 {
		err = fmt.Errorf("incomplete smartctl scan (exit %d)", status)
	}
	if err == nil && len(devices) == 0 {
		err = errors.New("no SMART devices found; check permissions (sudo) or specify a device and bridge type")
	}
	return devices, err
}
func (c Client) Read(ctx context.Context, d Device) Result {
	args := []string{"-j"}
	if d.Type != "" {
		args = append(args, "-d", d.Type)
	}
	args = append(args, d.Path)
	o, status, err := c.query(ctx, append([]string{"-a"}, args...)...)
	// Keep optional log failures separate from the health assessment. Some
	// SAT bridges support SMART attributes but reject general-purpose logs.
	if size, ok := o.Int("logical_block_size"); !c.SkipATAStatistics && err == nil && ok && size > 0 &&
		o.Child("device").Text("protocol") == "ATA" && o["ata_device_statistics"] == nil && ctx.Err() == nil {
		extra, code, readErr := c.query(ctx, append([]string{"-l", "devstat,1"}, args...)...)
		if readErr == nil && code&4 == 0 && extra["ata_device_statistics"] != nil {
			o["ata_device_statistics"] = extra["ata_device_statistics"]
		}
	}
	return Result{d, o, status, err}
}
