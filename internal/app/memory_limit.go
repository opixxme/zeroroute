// ZRouterX — optional memory limit helper ported from yanstd888/9routerx
// 6a9a2addd62f (O-2), renamed to the fork's env convention.
package app

import (
	"fmt"
	"runtime/debug"
	"strconv"
	"strings"
)

// memoryLimitUnits maps the accepted unit suffixes to their byte factors.
var memoryLimitUnits = map[string]float64{
	"":    1,
	"b":   1,
	"kib": 1 << 10,
	"k":   1 << 10,
	"mib": 1 << 20,
	"m":   1 << 20,
	"gib": 1 << 30,
	"g":   1 << 30,
	"tib": 1 << 40,
	"t":   1 << 40,
}

// ParseMemoryLimit parses a GOMEMLIMIT-style value ("512MiB", "1.5GiB",
// "2048", "0"). Empty input and zero leave the runtime unchanged. The
// upstream grammar accepts fractions and shorthand units; anything outside
// it is an error naming the offending value.
func ParseMemoryLimit(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	// Split the trailing ASCII letters as the unit; the number is the rest.
	end := len(trimmed)
	for end > 0 && isASCIILetter(trimmed[end-1]) {
		end--
	}
	number, unit := trimmed[:end], strings.ToLower(trimmed[end:])
	factor, ok := memoryLimitUnits[unit]
	if !ok {
		return 0, fmt.Errorf("GOMEMLIMIT: unknown unit %q", trimmed[end:])
	}
	value, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return 0, fmt.Errorf("GOMEMLIMIT: %q: %w", trimmed, err)
	}
	if value < 0 {
		return 0, fmt.Errorf("GOMEMLIMIT: negative value %q", trimmed)
	}
	bytes := value * factor
	// MaxInt64 rounded through float64 becomes 2^63, which would silently
	// pass an equality-only overflow check — compare against the float view
	// of MaxInt64 minus one so the boundary is refused.
	if bytes >= float64(int64(^uint64(0)>>1)-1) {
		return 0, fmt.Errorf("GOMEMLIMIT: %q overflows int64", trimmed)
	}
	return int64(bytes), nil
}

// ApplyMemoryLimit sets the Go soft memory limit from a GOMEMLIMIT-style
// value. Zero and empty values leave the runtime unchanged; an invalid value
// is returned as an error so the caller can log it without failing startup.
func ApplyMemoryLimit(raw string) error {
	limit, err := ParseMemoryLimit(raw)
	if err != nil {
		return err
	}
	if limit > 0 {
		debug.SetMemoryLimit(limit)
	}
	return nil
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
