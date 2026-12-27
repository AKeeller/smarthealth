package cli

import (
	"fmt"
	"strings"
	"unicode"
)

// Match identifiers as sequences of words. ATA labels can have underscores
// expanded into spaces, and a label like "A" must not match "ATA".
func identifierWords(s string) string {
	words := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	return strings.ToLower(strings.Join(words, " "))
}

// Redact only the finished reports, after model-specific interpretation and
// snapshot matching. Numbering is local to this invocation.
func (out *output) redact() {
	var identifiers []string
	for i := range out.Devices {
		r := &out.Devices[i]
		// "offline" is the fallback label for captures without a path.
		if path := identifierWords(r.Device); path != "" && path != "offline" {
			identifiers = append(identifiers, " "+path+" ")
		}
		if model := identifierWords(r.Model); model != "" {
			identifiers = append(identifiers, " "+model+" ")
		}
		r.Device, r.Model = fmt.Sprintf("Disk %d", i+1), ""
	}

	// Vendor labels, self-test descriptions and collection errors can
	// repeat identifiers. A failed scan may mention an unreported path.
	scrub := func(s string) string {
		if strings.Contains(strings.ToLower(s), "/dev/") {
			return "(redacted)"
		}
		text := " " + identifierWords(s) + " "
		for _, id := range identifiers {
			if strings.Contains(text, id) {
				return "(redacted)"
			}
		}
		return s
	}
	out.ScanError = scrub(out.ScanError)
	for i := range out.Devices {
		r := &out.Devices[i]
		r.DeviceType = scrub(r.DeviceType)
		r.Protocol = scrub(r.Protocol)
		for j := range r.Attributes {
			a := &r.Attributes[j]
			switch a.ID {
			case "collection", "last_attempt", "last_success":
				a.Interpretation = scrub(a.Interpretation)
				if s, ok := a.Value.(string); ok {
					a.Value = scrub(s)
				}
			}
			if strings.HasPrefix(a.ID, "ata_") {
				a.Name = scrub(a.Name)
			}
		}
	}
}
