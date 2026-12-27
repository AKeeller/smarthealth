# Test data

The following JSON samples retain factual measurements and structured fields from
[smartctl_exporter captures](https://github.com/prometheus-community/smartctl_exporter/tree/219b31b5b02f403d91b5d47179401d2f4295898b/testdata).
We extracted a subset, excluding serial numbers, WWNs, unique logical unit IDs,
timestamps, command lines and detailed error records.

| Fixture | Source file |
| --- | --- |
| hdd | WDC_WD20EFRX-68EUZN0_17.json |
| ssd | SAMSUNG_MZ7WD240HAFV-00003_21.json |
| nvme | KXG60ZNV512G_TOSHIBA_2.json |
| sas | HITACHI_H109060SESUN600G_10.json |
| crc | HGST_HUS724020ALE640_28.json |

The rtl9210b sample uses selected anonymous measurements from the
[Realtek USB NVMe report in issue 279](https://github.com/prometheus-community/smartctl_exporter/issues/279).

The 870-qvo fixture reconstructs selected values from a user-provided
smartctl 7.4 text report without device identifiers.

All remaining JSON files are synthetic scenarios. They isolate SMART PASSED
with failing media, high SSD wear, ATA raw-value ambiguity, incomplete NVMe
logs, unavailable SMART, SATA translation with an aborted test and exit 64,
and a Realtek device with multiple simultaneous warning bits. The SAT bridge
fixture models the interface seen by smartctl. Its bus cannot be inferred
from the SAT device type alone.

TestTerminal generates the 40- and 80-column golden files from the nvme and
failing samples. TestMarkdown combines those samples in `golden/report.md`
using synthetic device paths.
