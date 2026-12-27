# JSON interface, schema 1

`smarthealth --json` emits one object. Invalid CLI arguments produce a usage
error on stderr. A scan failure can leave an empty devices array. Malformed
scan entries set `scan_error` and valid devices are still inspected.
Inspections that fail still have an entry. If collection stops before all
devices are inspected, `scan_error` reports the interruption and `devices`
contains only the attempted devices. Consumers should check the process exit
code and then examine all devices.

`--from-file` accepts a raw, single-device smartctl capture. Combine it with
`--json` to produce the same schema offline. The `device` field uses the
recorded device name or `offline` when absent. Input errors exit 4 with a
message on stderr. A saved smarthealth report cannot serve as raw input.

With `--redact`, the `device` field contains a per-report label such as
`Disk 1` and the optional `model` field is omitted. Labels follow report
order and cannot be used to match devices between runs. Diagnostic text
that repeats a path or model can be replaced with `(redacted)`. The schema
version, health assessment, units and numeric measurements stay the same.

A typical empty scan response is

```json
{
  "schema_version": 1,
  "version": "0.1.0",
  "devices": [],
  "scan_error": "no SMART devices found; check permissions (sudo) or specify a device and bridge type"
}
```

| Device field | Meaning |
| --- | --- |
| device, device_type, protocol, model | Requested path and available identifiers. Type can be a bridge driver. |
| capacity_bytes | Optional decimal byte count |
| smart_passed | Manufacturer assessment, true, false or null |
| smartctl_exit | Combined smartctl mask. Zero also serves as the initial mask if no exit was obtained. Check collection findings. |
| health | GOOD, WARNING, CRITICAL or UNKNOWN |
| diagnostics | COMPLETE, PARTIAL or UNAVAILABLE |
| temperature_celsius | Optional signed current reading in °C, independent of locale and unit flags |
| endurance_remaining_percent | Optional NVMe estimate in [0,100] |
| attributes | Ordered findings, including supplementary details by default |
| recommendations | Array of human-readable actions |

Each finding has an id, name, category, value, status and interpretation.
A unit may be present (bytes, bytes/day, min, h, °C, %, mask). Value may be
an integer, boolean, string or null. Use an arbitrary precision JSON decoder for large
counters. Status also allows INFO. An optional `advisory: true` marks a
warning that does not change overall health. Use protocol and id together.
ATA IDs alone cannot determine semantics across models. Presentation text may
change. Ignore unknown fields and reject unsupported schema versions.

Optional NVMe sensor findings use IDs `temperature_sensor_1` through
`temperature_sensor_8`. A missing slot leaves a gap. Each reading is an
integer in °C with status INFO. The top-level `temperature_celsius` remains
the composite reading.

With `--since FILE`, a successful comparison adds the `daily_writes`
attribute (INFO, unit `bytes/day`). Its integer value is the average
increase in host writes per 24 hours, rounded to the nearest byte.
If the rate is unavailable, the attribute is omitted and stderr explains
why. Only the current device appears in `devices`. Matching identifiers
and timestamps stay out of the report.

For example, one attribute in the recorded NVMe fixture is

```json
{
  "id": "unsafe_shutdowns",
  "name": "Unsafe shutdowns",
  "category": "power",
  "value": 15,
  "status": "WARNING",
  "interpretation": "Unclean shutdown history",
  "advisory": true
}
```

`--warnings-only` filters attributes after assessment. The grade, coverage
and recommendations remain unchanged.
