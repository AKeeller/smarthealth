# Disk health report

| Device | Health | Diagnostics | Temperature | Endurance left | Capacity | Model |
| --- | --- | --- | ---: | ---: | ---: | --- |
| /dev/nvme0 | **GOOD** | COMPLETE | 37°C | 99% | 512.1 GB | KXG60ZNV512G TOSHIBA |
| /dev/sda | **CRITICAL** | COMPLETE | 39°C | — | — | — |

## /dev/nvme0

| Attribute | Value | Status | Interpretation |
| --- | ---: | --- | --- |
| SMART health | Passed | GOOD | Manufacturer assessment |
| Temperature | 37°C | GOOD | Below advisory limit (70°C) |
| Critical warning | 0x00 | GOOD | No active warnings |
| Unsafe shutdowns | 15 | ADVISORY | Unclean shutdown history |
| Media errors | 0 | GOOD | No recorded events |

### SSD statistics

| Attribute | Value | Status | Interpretation |
| --- | ---: | --- | --- |
| Available spare | 100% | GOOD | At or above threshold |
| Percentage used | 1% | GOOD | Low estimated wear |
| Data read | 8.1 TB | INFO | Lifetime host reads |
| Data written | 2.0 TB | INFO | Lifetime host writes |
| Power-on hours | 12,173 h | INFO | 1.4 years of operation |
| Power cycles | 30 | INFO | Lifetime power cycles |

### Recommendations

- Check for recurring unsafe shutdowns.

## /dev/sda

| Attribute | Value | Status | Interpretation |
| --- | ---: | --- | --- |
| SMART health | Passed | GOOD | Manufacturer assessment |
| Temperature | 39°C | GOOD | Below advisory limit (50°C) |
| Reallocated sectors | 128 | WARNING | Remapping recorded |
| Pending sectors | 24 | CRITICAL | Potentially unreadable sectors |
| Offline uncorrectable | 8 | CRITICAL | Uncorrectable reads recorded |

### Recommendations

- Back up important data immediately.
- Compare media counters with a later snapshot.
