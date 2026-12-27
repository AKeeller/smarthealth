package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the actual process boundary with no dependency on installed tools.
func TestProcess(t *testing.T) {
	if os.Getenv("SMARTHEALTH_TEST_CHILD") == "1" {
		os.Args = []string{"smarthealth", os.Getenv("SMARTHEALTH_TEST_FLAG")}
		main()
	}
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMARTHEALTH_TEST_CHILD", "1")
	t.Setenv("PATH", dir)
	t.Setenv("NO_COLOR", "1")
	run := func(flag string, want int) []byte {
		t.Helper()
		t.Setenv("SMARTHEALTH_TEST_FLAG", flag)
		cmd := exec.Command(exe, "-test.run=^TestProcess$")
		if flag == "--from-file=-" {
			cmd.Stdin = strings.NewReader(`{"smart_status":{"passed":false}}`)
		}
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want || strings.Contains(string(out), "\033") {
			t.Fatalf("%v %s", err, out)
		}
		return out
	}
	if !strings.Contains(string(run("--json", 3)), "smartmontools") {
		t.Fatal("missing install hint")
	}
	if !strings.Contains(string(run("--from-file=-", 2)), "CRITICAL") {
		t.Fatal("did not assess stdin without smartctl")
	}
	script := `#!/bin/sh
case "$*" in
 "--scan-open -j") echo '{"devices":[{"name":"/dev/sda","type":"sntrealtek"},{"name":"/dev/sdb","type":"sat"},{"name":"/dev/sdc","type":"sat"}]}' ;;
 "-a -j -d sntrealtek /dev/sda") /bin/cat ../../testdata/fixtures/rtl9210b.json ;;
 "-a -j -d sat /dev/sdb") echo '{"smartctl":{"exit_status":2}}'; exit 2 ;;
 "-a -j -d sat /dev/sdc") /bin/cat ../../testdata/fixtures/usb-sata.json; exit 64 ;;
 *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "smartctl"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Devices []struct {
			Health string
			Exit   int `json:"smartctl_exit"`
		}
	}
	b := run("--json", 3)
	if json.Unmarshal(b, &result) != nil || len(result.Devices) != 3 || result.Devices[0].Health != "GOOD" || result.Devices[1].Health != "UNKNOWN" || result.Devices[2].Exit != 64 || result.Devices[2].Health != "GOOD" {
		t.Fatal(string(b))
	}
	if !strings.Contains(string(run("--summary", 3)), "/dev/sdc") {
		t.Fatal("missing last device")
	}
}
