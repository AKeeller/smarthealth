# smarthealth

Read a Linux disk health report in one command. **smarthealth** collects
structured data from smartctl, explains the measurements and suggests what
to check next. It works over SSH or from a saved capture and exits after
one report.

A disk can pass the manufacturer's SMART check and still have trouble reading
data. This example uses a simulated failing HDD.

```text
/dev/sda
────────────────────────────────────────────────────────────────────────────────
Health       CRITICAL
Diagnostics  COMPLETE
Temperature  39°C

ATTRIBUTE               VALUE         STATUS    INTERPRETATION
SMART health            Passed        GOOD      Manufacturer assessment
Temperature             39°C          GOOD      Below advisory limit (50°C)
Reallocated sectors     128           WARNING   Remapping recorded
Pending sectors         24            CRITICAL  Potentially unreadable sectors
Offline uncorrectable   8             CRITICAL  Uncorrectable reads recorded

Recommendations
• Back up important data immediately.
• Compare media counters with a later snapshot.
```

## Install on Linux

### Debian and Debian-based distributions

To receive updates through APT, follow the
[repository setup instructions](https://apt.amoruso.dev/#setup) once.
Then install smarthealth from the configured repository.

```sh
sudo apt update
sudo apt install smarthealth
smarthealth --version
```

APT installs smartmontools automatically. Run `sudo smarthealth` to check
your disks. Future versions arrive through normal APT upgrades. To remove
the package, run `sudo apt remove smarthealth`.

**Raspberry Pi users** should check the OS architecture with
`dpkg --print-architecture`. A 64-bit OS uses `arm64`. A 32-bit OS needs
`armhf` and an ARMv7 or newer CPU. Check `uname -m` on 32-bit systems.
ARMv6 devices such as the original Pi Zero are unsupported.

### Manual downloads

To install a specific release or use a standalone binary, download the
matching file and its release's `checksums.txt` from
[GitHub Releases](https://github.com/AKeeller/smarthealth/releases).
Choose the architecture of your Linux userspace.

| Linux userspace | Debian and archive suffix | Go target |
| --- | --- | --- |
| x86-64 | amd64 | amd64 |
| 64-bit ARM | arm64 | arm64 |
| ARMv7 hard float | armhf | arm, GOARM=7 |
| 32-bit x86 | i386 | 386 |

In the download directory, run `sha256sum --ignore-missing -c checksums.txt`.
Confirm that the file you selected is listed as OK before continuing.
Set `version` to the downloaded version without the leading `v`.

#### Local Debian package

```sh
version=0.2.2
sudo apt install "./smarthealth_${version}_$(dpkg --print-architecture).deb"
```

Repeat with the newer file to upgrade a manual installation. If smartmontools
is already installed, you can also use `sudo dpkg -i` with the package path.

#### Standalone binary

Install smartmontools with the system package manager. Use a recent 7.x
version with JSON support, especially for USB bridges. For example, on ARM64:

```sh
version=0.2.2
tar xzf "smarthealth_${version}_linux_arm64.tar.gz"
sudo install -m755 smarthealth /usr/local/bin/smarthealth
sudo install -Dm644 man/smarthealth.1 /usr/local/share/man/man1/smarthealth.1
```

## Usage

```sh
smarthealth --help
smarthealth --version
sudo smarthealth                           # discover accessible disks
sudo smarthealth /dev/sda
sudo smarthealth /dev/sda /dev/nvme0
sudo smarthealth --summary                 # LEFT is estimated NVMe endurance
sudo smarthealth --celsius /dev/sda        # show readings and limits in °C
sudo smarthealth --fahrenheit /dev/sda     # show readings and limits in °F
sudo smarthealth --warnings-only           # warnings, critical and unknown
sudo smarthealth --all                     # include unclassified ATA values
sudo smarthealth --no-color
sudo smarthealth --timeout 45s --json > report.json
sudo smarthealth -d sat /dev/sda
sudo smarthealth -d sntrealtek /dev/sdb
```

Place options before devices. Use `--summary` separately from JSON, all or
warnings-only. DATA summarizes core diagnostic coverage as FULL, PART or NONE.
Default timeout is 30 seconds per scan or disk. Run without sudo
when you have device access. The program never invokes sudo, starts a test
or changes drive settings. Reading a disk may wake it.

For text reports, smarthealth checks `LC_ALL`, `LC_MEASUREMENT`, then
`LANG` and uses the first nonempty value. US locales such as `en_US.UTF-8`
and `es_US` default to Fahrenheit. Everything else defaults to Celsius,
including `C`, `C.UTF-8`, `POSIX` and missing or unrecognized locales.

Use either `--celsius` or `--fahrenheit` to override the default, especially
when the environment differs over SSH or under sudo. The same rules apply
to saved captures and redirected text. Fahrenheit readings and limits are
rounded to the nearest whole degree. JSON always uses Celsius. Raw vendor
values in `--all` stay unchanged.

Detailed reports show power cycles by default when available. NVMe and
SATA SSD reports group them with power-on hours, wear and lifetime host
I/O under **SSD STATISTICS**. Use `--all` to see
individual NVMe temperature sensors. The composite temperature determines
thermal status. Unverified vendor units stay labeled, and missing totals
are omitted.

Color is automatic on interactive terminals. Set `NO_COLOR` or pass
`--no-color` to disable it. Redirected output is plain text. Reports exclude
serial numbers, WWNs and raw smartctl payloads. Paths and models are visible
by default.

## Markdown reports

Use `--markdown` to generate a report for a GitHub issue. The
[example report](testdata/golden/report.md) shows a healthy SSD alongside a
failing disk.

```sh
sudo smarthealth --markdown --summary > overview.md
smarthealth --from-file disk.json --markdown --redact > report.md
smarthealth --from-file disk.json --markdown --redact --warnings-only > findings.md
```

The overview table shows health and diagnostic coverage for each disk.
Omit `--summary` for findings, SSD statistics and recommendations. Use
`--all` for supplementary attributes. Markdown follows the text temperature
settings and ignores terminal colors and width. Choose one output format
per run, either `--markdown` or `--json`.

## Sharing a report

Add `--redact` to a terminal, Markdown or JSON report to hide device paths
and model names. Each run labels disks in report order (`Disk 1`, `Disk 2`,
and so on). These labels can change between scans. Redaction happens after
the assessment, so device-specific checks and `--since` still work.

```sh
sudo smarthealth --summary --redact
smarthealth --from-file disk.json --redact --json > report.json
```

Review the result before posting it. Capacity, protocol, usage counters,
vendor-specific findings and other measurements may still identify a drive.
The original capture stays unchanged and can contain private identifiers.

## Analyze a saved capture

Save the JSON from one device on the source machine. Raw captures can include
serial numbers and other identifiers, so keep the file private.

```sh
sudo smartctl -a -j /dev/sda > disk.json
```

On the same machine or another host, read the file or pass it on stdin.
Offline analysis needs only the smarthealth binary and access to the input.
It never runs smartctl, scans disks or opens a device named in the capture.

```sh
smarthealth --from-file disk.json
smarthealth --from-file disk.json --summary
smarthealth --from-file - --fahrenheit < disk.json
smarthealth --from-file disk.json --json > report.json
```

Use one raw smartctl JSON object. Scan listings and reports already produced
by `smarthealth --json` are rejected. Omit device paths and `-d` in offline
mode. Missing optional logs stay missing. A partial capture can still show
actionable findings, even when smartctl recorded a command failure.

## Average daily SSD writes

Use `--since` with an earlier raw smartctl capture and either a later capture
or one explicit live device. One of the files can be `-` for stdin.

```sh
smarthealth --from-file today.json --since last-week.json
sudo smarthealth --since last-week.json /dev/nvme0
```

The **Daily writes** row shows the increase in lifetime host writes per
24 hours of elapsed time. The captures need timestamps, matching drive
identifiers and comparable counters. Use the same capture options each time.
For SATA SSDs that support Device Statistics, include page 1 with
`sudo smartctl -a -l devstat,1 -j /dev/sda > disk.json`.

If a rate cannot be established, smarthealth explains why on stderr and
still reports the current disk's health. Only the current capture affects
the grade and exit code. Use detailed text, Markdown or JSON with `--since`.
`--summary` and `--warnings-only` omit usage statistics and cannot be combined
with `--since`.

## Shell completion

Debian packages install completion for Bash, Zsh and Fish. Start a new
shell after upgrading. Bash needs `bash-completion` for automatic loading.
Zsh needs its completion system initialized with `compinit`.

Try pressing Tab after `smarthealth --wa`, `smarthealth -d sntr` or
`smarthealth /dev/sd`. Completion uses local filenames and never runs
smartctl. The suggested device types and timeouts are examples. You can
still type any supported value. Completion after `sudo` depends on the
shell's own sudo completion.

For a standalone binary, run the snippet for your shell as your normal user.

**Bash** with bash-completion

```bash
dir="${BASH_COMPLETION_USER_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/bash-completion}/completions"
mkdir -p "$dir"
smarthealth completion bash > "$dir/smarthealth"
```

For the current Bash session you can also run `source <(smarthealth completion bash)`.

**Zsh**

```zsh
mkdir -p ~/.zfunc
smarthealth completion zsh > ~/.zfunc/_smarthealth
```

Add `fpath=(~/.zfunc $fpath)` to `~/.zshrc` before your existing `compinit`
call. If needed, add `autoload -Uz compinit && compinit` just after it.

**Fish**

```fish
mkdir -p $__fish_config_dir/completions
smarthealth completion fish > $__fish_config_dir/completions/smarthealth.fish
```

Start a new shell to load the script. Regenerate manually installed
scripts after upgrading the standalone binary.

## What the results mean

* **GOOD** indicates no active issue under the current policy. It can include
  advisories for previous unsafe shutdowns, cable errors or moderate wear.
* **WARNING** calls for investigation, for example after media errors or high wear.
* **CRITICAL** calls for prompt action such as securing data or addressing
  overheating. Read the finding before deciding to replace hardware.
* **UNKNOWN** indicates insufficient evidence. **INFO** labels usage data.

NVMe wear is advisory at 50%, high at 80% and critical from 100% used.
Estimated endurance is independent of overall health. Diagnostic coverage
describes the evidence available for assessment. A passing snapshot cannot
predict future reliability. Keep independent backups.

| Exit | Meaning |
| --- | --- |
| 0 | Good with complete core diagnostics |
| 1 | Warning |
| 2 | Critical |
| 3 | Incomplete, inaccessible, unknown or empty scan |
| 4 | Invalid arguments, unreadable or invalid capture, output failure or application error |

For multiple disks, critical takes precedence over warning, then incomplete,
then good. Inspect every device in [JSON](docs/json.md) to catch simultaneous
issues. See [interpretation rules and sources](docs/interpretation.md).

## Compatibility and limitations

Discovery uses `smartctl --scan-open -j`. Each device gets a
`smartctl -a -j` read, preserving discovered types. ATA devices may receive
a second read-only query (`-l devstat,1`) for host read and write totals.
`--summary` and `--warnings-only` skip this extra query. Use `--device-type`
with explicit paths for a manual override. Supported interfaces include SATA
HDDs and SSDs, NVMe, standard SCSI/SAS error counters and SMART passthrough
over USB. Support depends on the bridge firmware and installed smartctl.
Common drivers include sat, sntrealtek, sntjmicron and sntasmedia. Check
`smartctl --help` for local availability. If automatic discovery misses
a disk, try the explicit device and its documented type.

Some controllers filter SMART logs. Hardware RAID, legacy interfaces, eMMC
and SD cards have no dedicated support. ATA vendor encodings vary. Unknown
values are available for inspection without guessing a lifetime percentage.
Smarthealth runs once, stores no history and performs no automatic repairs.

## Build and contribute

Use Go 1.26 or newer, Make and Git. The only direct external Go module is
golang.org/x/term. Tests use anonymized and synthetic fixtures and require
neither root, hardware nor smartctl.

```sh
make build
./smarthealth --help
make check
go test -race ./...
make packages VERSION=0.1.0
```

Set `GOOS` and `GOARCH` to build a binary for a specific operating system and
architecture. For example, this builds Linux ARM64:

```sh
make build GOOS=linux GOARCH=arm64
```

On a clean release tag such as `v0.2.0`, `make build` reports `0.2.0`.
Between tags it embeds a version such as `0.2.0-dev.3+abc1234`. Tracked
changes add a `-dirty` suffix. Without a reachable release tag the version
is `dev`. Pass `VERSION=...` to override detection.

The output is `./smarthealth` and may not run on the machine that built it if
that machine has a different OS or architecture.

`make packages` requires a clean release tag or an explicit numeric version
such as `VERSION=0.1.0`. It builds release artifacts for all four supported
Linux architectures: `amd64`, `arm64`, `armhf` and `i386`. It writes Debian
packages, standalone `.tar.gz` archives and `checksums.txt` to `dist/`. This
target does not use `GOOS` or `GOARCH` to select one architecture. It requires
Bash, `dpkg-deb` with `--root-owner-group`, `tar`, `gzip`, `cmp` and `shasum`.

On Debian, install build-essential, git, dpkg-dev and libdigest-sha-perl plus
a suitable Go toolchain. No root access is needed to build the packages.

See [contributing](CONTRIBUTING.md) for fixtures, testing and releases.
Distributed under the [MIT license](LICENSE).
