# How smarthealth assesses a disk

Each assessment uses one snapshot. The application cannot establish an error
rate, predict a failure date, certify a backup or tell whether a past incident
is recurring. The manufacturer's assessment is retained separately in
`smart_passed`. A critical finding takes priority over a warning. A warning
takes priority over incomplete coverage. An advisory is a visible warning
that leaves the disk grade unchanged. Recommendations follow the specific
observations. Immediate backup advice suppresses suggestions to run a test.

Markdown uses the same assessments, units and filters as the terminal.
It labels historical or informational warnings that leave the grade
unchanged as ADVISORY. JSON represents these findings with
`status: WARNING` and `advisory: true`. If discovery is incomplete, the
Markdown report includes the scan error even when some disks were read.

Redaction applies to the finished report before formatting and summary
diagnostics. Drive identification, model-specific rules and matching for
daily writes use the original data. Numbered labels last for one report.
Redaction does not modify the source capture. Keep that file private.

Detailed terminal and Markdown reports show power cycles by default.
A reported zero is distinct from an absent counter, which is omitted.
The count is informational and does not affect the health grade. ATA
reports keep power cycles after power-on hours even when one counter
comes from the raw attribute table.

## Coverage

COMPLETE means the core checks below were possible. Optional logs and counters
vary by device, firmware, smartmontools version and USB bridge. Their absence
does not establish that a test passed, or even that it ran.

* Require manufacturer status, a valid current temperature and protocol data.
* NVMe needs a warning mask, available spare and threshold, percentage used
  and a media error counter.
* SATA HDDs need recognized simple counts for reallocated, pending and offline
  uncorrectable sectors. SATA SSDs need the reallocation counter. A missing
  rotation rate uses the stricter disk rule and disables spin-specific advice.
* SAS needs read and write uncorrected error counts.

Missing core evidence prevents GOOD. With some readings available, coverage
is PARTIAL. If neither a core set nor usable health or temperature evidence
is available, coverage can be UNAVAILABLE. Partial command failures, invalid
counters, conflicting masks and absent NVMe error-log or shutdown counts also
mark coverage partial. A positive finding remains actionable even with missing
data. If collection fails, we still assess returned evidence such as a high
temperature, an NVMe warning mask, grown defects or a failed self-test.
Unreported optional measurements are omitted. An unknown attribute can
also mean an inconclusive test without loss of core coverage.

## Collection and exit bits

The [smartctl manual](https://manpages.debian.org/trixie/smartmontools/smartctl.8.en.html)
defines JSON output, device types, SAT translation, normalized attribute
thresholds and the exit mask. The collector combines process and JSON exit
bits so an embedded failure survives a wrapper. It never uses shell expansion.

Offline input uses the same decoder and assessment. Only the recorded
`smartctl.exit_status` mask and messages are available. Failures recorded in
the capture remain findings on that disk. An unreadable or malformed file
is an input error (exit 4). Offline analysis has no way to retrieve missing
logs, including the optional ATA Device Statistics page.

| Mask | Application treatment |
| --- | --- |
| 1, 2 | Invocation or access failure. Preserve useful JSON and report incomplete coverage. |
| 4 | SMART command or checksum failure. Mark the report partial. |
| 8, 16 | Failing disk or current prefailure threshold breach. Critical, secure the data. |
| 32 | Age-related or historical threshold event. Advisory. |
| 64, 128 | Errors in error or self-test history. Advisory pending detailed evidence. |

A failed manufacturer assessment independently warrants CRITICAL. A positive
assessment only reports what the device returned. Passing drives can still
have unstable sectors or exhausted endurance.

## NVMe

See the [NVM Express Base Specification 2.3, SMART / Health Information and Device Self-test log pages](https://nvmexpress.org/wp-content/uploads/NVM-Express-Base-Specification-Revision-2.3-2025.08.01-Ratified.pdf)
and [smartmontools NVMe JSON implementation](https://github.com/smartmontools/smartmontools/blob/main/src/nvmeprint.cpp).

Any active critical warning bit is critical. Bits 0 through 5 mean low spare,
temperature outside operating limits, degraded reliability, read-only media,
failed volatile memory backup and unreliable persistent memory region.
Bits 6 and 7 are reported without assigning a cause. Where two masks disagree
we preserve active bits and flag the conflict. Spare strictly below the
reported threshold is independently critical. Equality alone is allowed.

Percentage used estimates consumption of rated endurance. The following
bands are application policy in [DefaultPolicy](../internal/health/report.go).
The intermediate bands provide time for monitoring and replacement planning.

| Used | Attribute | Effect |
| --- | --- | --- |
| 0–49% | GOOD | Low estimated wear |
| 50–79% | WARNING | Moderate wear advisory |
| 80–99% | WARNING | High wear raises the disk grade to warning |
| 100–255% | CRITICAL | Estimated endurance consumed. Verify backups and plan replacement. |

Remaining endurance is max(0, 100 − used). Values can exceed 100% used.
Consumption of the estimate does not imply immediate failure.

One reported data unit represents 1,000 × 512 bytes, rounded up by the
controller. Host commands count operations. Busy time and warning and
critical temperature times count minutes. Conversion uses arbitrary-precision
integers before rounding for display. Hours and power cycles describe usage
only. A positive media or integrity error count warrants a warning and backup
review. Error-log entries can reflect rejected commands. They, prior thermal
events and unsafe shutdowns receive advisories because a lifetime count
cannot date an event or establish a trend.

## Temperature

The NVMe composite reading determines thermal status.
[smartctl's NVMe log](https://github.com/smartmontools/smartmontools/blob/main/src/nvmeprint.cpp)
can also contain up to eight numbered temperature sensors. Preserve their
positions, including gaps and equal values. A valid integer reading from
−100°C to 200°C is informational. Missing or invalid optional readings leave
coverage unchanged. An individual sensor cannot replace a missing composite.

Device limits take priority, using smartctl Celsius fields including
`temperature.op_limit_max`, `critical_limit_max`, SCSI `drive_trip` and
`nvme_composite_temperature_threshold`. At or above a limit triggers its
severity. Without a device limit we use advisory warning/critical pairs
of 50/60°C for ATA and SCSI and 70/85°C for NVMe. These are conservative
screening choices to prompt cooling checks, not rated limits. We allow
higher controller temperatures for NVMe. A fallback critical limit at or
below a device warning is suppressed. Consult the drive's own data sheet.

The assessment compares readings and limits in Celsius. Text reports follow
the [Unicode CLDR default temperature preferences](https://github.com/unicode-org/cldr/blob/release-48/common/supplemental/units.xml#L561-L564)
and use Fahrenheit for US locales and Celsius elsewhere. The first nonempty
value of `LC_ALL`, `LC_MEASUREMENT` and `LANG` determines the locale.
Either `--celsius` or `--fahrenheit` overrides this choice.

Fahrenheit reports convert temperatures and limits after assessment,
rounding to the nearest whole degree. For example, 37°C displays as 99°F
and a 70°C limit as 158°F. The health grade, exit code and JSON report
stay the same.

`--all` preserves raw ATA values because even an attribute named
`Temperature_Celsius` can pack several readings into a single integer.

## SATA HDDs and SSDs

SATA uses ATA commands, including through many SAT bridges. We match both ID
and smartctl name. The [smartmontools drive database](https://github.com/smartmontools/smartmontools/blob/main/drivedb/drivedb.h)
supplies model-specific labels. [Seagate explains the limits of raw attributes](https://www.seagate.com/support/kb/how-do-i-interpret-smart-diagnostic-utilities-results-203971en/).
[Backblaze's HDD observations](https://www.backblaze.com/blog/?p=67631)
motivate monitoring 5, 187, 188, 197 and 198. The severity choices below are
local policy. They do not extrapolate fleet statistics to an individual drive.

* Current normalized values at or below positive thresholds, or smartctl's
  explicit failure marker, take priority as separate findings. Prefailure
  flags make these critical. Other current failures warn. Past ones are advisory.
* Simple nonzero pending (197) and offline uncorrectable (198) counts
  warrant immediate backup because reads may fail. Reallocation (5) or
  reported uncorrectable errors (187) warn because recovery or remapping may
  already have occurred. Spin retries (10) warn only for rotating drives.
* CRC events (199) point to the interface. Check the connection on recurrence.
  Timeouts (188) have multiple possible causes including power or cabling.
  A nonzero packed raw timeout value gets an advisory without claiming an
  exact event count. Other composite encodings are left uninterpreted.
* Prefer [ATA Device Statistics](https://github.com/smartmontools/smartmontools/blob/main/src/ataprint.cpp)
  page 1, offsets 0x18 (written) and 0x28 (read). Multiply valid, unnormalized
  logical sector counts by the reported logical block size. The optional query
  uses the same device type. Its failure leaves the primary assessment intact.
  Summary and warnings-only reports skip this query because they omit usage totals.
  Missing totals are omitted. Raw attributes remain visible in JSON and `--all`.
* Power-on hours (9) and cycles (12) prefer structured top-level readings.
  Lifetime LBA fields (241/242) retain vendor units by default. On an 870 QVO
  SSD reporting 512-byte logical sectors, a simple Total_LBAs_Written (241)
  uses [Samsung’s 512-byte conversion](https://download.semiconductor.samsung.com/resources/others/SSD_Application_Note_SMART_final.pdf).
  This is a model-specific application of Samsung’s guidance. The raw count
  remains available with `--all` and JSON. Writes cannot establish reads.
* [Kingston MKP-306.2, attribute 231](https://media.kingston.com/support/downloads/MKP_306_SMART_attribute.pdf)
  defines a normalized life index influenced by both spare blocks and wear.
  On database-recognized SKC100S3 and SKC300S37A SSDs with SSD_Life_Left,
  1–20 warrants planning replacement. Other named wear indicators use
  normalized values for information only. No universal ATA percentage is inferred.
* Historical ATA log entries prompt review. Unknown raw fields are available
  with `--all` or JSON. Ambiguous values cannot establish good media health.

## Average daily SSD writes

The health grade always uses the current capture. For an optional write
rate, both snapshots must describe SSDs with matching protocol, model and
serial number or a matching complete ATA WWN. A masked serial alone cannot
establish identity. Conflicting identifiers or reported capacities prevent
comparison. Paths can change. Matching uses the original
[ATA](https://github.com/smartmontools/smartmontools/blob/main/src/ataprint.cpp)
or [NVMe](https://github.com/smartmontools/smartmontools/blob/main/src/nvmeprint.cpp)
identifiers in memory. Reports omit serial numbers and WWNs.

NVMe counters must have the same SMART log namespace scope. When both logs
omit the namespace ID, reject known multi-namespace controllers and malformed
or conflicting namespace information. ATA requires the same logical sector
size and the same counter source in both captures. A switch between Device
Statistics and a model-specific LBA counter can introduce a discontinuity.

Subtract the two verified lifetime byte counts before scaling. Multiply by
86,400 and divide by the positive difference in the two
[`local_time.time_t` timestamps](https://github.com/smartmontools/smartmontools/blob/main/src/smartctl.cpp).
Round once to the nearest byte per day using integer arithmetic. This average
includes powered-off time. A zero increase is valid. Missing measurements,
reversed or equal timestamps and a decreasing counter prevent a rate.

## SAS and self-tests

[smartmontools SCSI](https://github.com/smartmontools/smartmontools/blob/main/src/scsiprint.cpp)
publishes grown defect counts and read/write/verify uncorrected errors.
Positive values warn because they document earlier media problems. Corrected
errors alone are not failure evidence.

Logs are newest first. We separate the latest logged attempt from the newest
success, retaining test type and lifetime hours where available. ATA uses
the status high nibble from the [ATA log](https://github.com/smartmontools/smartmontools/blob/main/src/ataprint.cpp).
NVMe and SCSI use result codes directly. Zero is success. NVMe 5–7,
[SCSI 4–7](https://github.com/smartmontools/smartmontools/blob/main/src/scsiprint.cpp#L1033-L1049)
and ATA 4–8 on the latest attempt warrant investigation. SCSI reserves code 8.
Aborted, interrupted, running or unsupported results are inconclusive.
An older success never clears a later failure. If the device reports a test
in progress, we show it separately and suppress advice to start another test.
The program issues no test or configuration commands.
