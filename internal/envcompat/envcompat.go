// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Package envcompat prefers ZEROROUTE_ and accepts ZROUTERX_ indefinitely.
// Older spellings such as 9ROUTERX_ still work with a migration warning.
package envcompat

import (
	"os"
	"strconv"
	"strings"
	"sync"
)

const (
	envPrefixCompatible = "ZROUTERX_"
	envPrefixLegacy     = "9ROUTERX_"
)

// logged dedupes the deprecation warning so a hot path polling the same
// variable warns once per process, not once per request.
var (
	loggedMu sync.Mutex
	logged   = map[string]bool{}
)

// Resolve either spelling in the same order, preserving the position of
// generic keys and explicit legacy fallbacks supplied by the caller.
func expand(names []string) []string {
	out := make([]string, 0, len(names)*3)
	for _, name := range names {
		suffix, ok := strings.CutPrefix(name, "ZEROROUTE_")
		if !ok {
			suffix, ok = strings.CutPrefix(name, envPrefixCompatible)
		}
		if ok {
			out = append(out, "ZEROROUTE_"+suffix, envPrefixCompatible+suffix, envPrefixLegacy+suffix)
		} else {
			out = append(out, name)
		}
	}
	return out
}

// Getenv returns the first non-empty value among the given names, in order.
// A name that is not the first is treated as deprecated: when it answers, a
// one-time warning names both spellings. Empty names are skipped, so callers
// can build the list conditionally. Every ZROUTERX_ name automatically falls
// back to its 9ROUTERX_ spelling before later names are consulted.
func Getenv(names ...string) string {
	expanded := expand(names)
	for i, name := range expanded {
		if name == "" {
			continue
		}
		value := os.Getenv(name)
		if value == "" {
			continue
		}
		if i > 0 && !strings.HasPrefix(name, envPrefixCompatible) {
			warnOnce(expanded[0], name)
		}
		return value
	}
	return ""
}

// GetPositiveInt returns the first positive integer among names. Invalid and
// nonpositive values fall through to later candidates. Valid pre-rename values
// warn only when selected.
func GetPositiveInt(names ...string) (int, bool) {
	expanded := expand(names)
	current := currentName(expanded)
	for _, name := range expanded {
		if name == "" {
			continue
		}
		value := os.Getenv(name)
		if value == "" {
			continue
		}
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 {
			continue
		}
		if isLegacyName(name) {
			warnOnce(current, name)
		}
		return n, true
	}
	return 0, false
}

func currentName(expanded []string) string {
	for _, name := range expanded {
		if strings.HasPrefix(name, "ZEROROUTE_") {
			return name
		}
	}
	if len(expanded) > 0 {
		return expanded[0]
	}
	return ""
}

func isLegacyName(name string) bool {
	return strings.HasPrefix(name, envPrefixLegacy) || strings.HasPrefix(name, "NINEROUTER_")
}

// warnOnce prints the deprecation warning one time per (new, old) pair.
func warnOnce(current, legacy string) {
	loggedMu.Lock()
	defer loggedMu.Unlock()
	key := current + "\x00" + legacy
	if logged[key] {
		return
	}
	logged[key] = true
	// A plain stderr line: this runs before/without the structured logger in
	// some call sites, and the warning must survive either way.
	os.Stderr.WriteString("WARNING: environment variable " + legacy +
		" is deprecated; rename it to " + current + " (the old name still works)\n")
}

// IsDeprecatedSet reports whether any fallback name carries a value while the
// current name does not — the shape a startup doctor check wants. The current
// ZROUTERX_ name is expanded to include its 9ROUTERX_ spelling.
func IsDeprecatedSet(current string, legacy ...string) bool {
	expanded := expand(append([]string{current}, legacy...))
	for i, name := range expanded {
		if name != "" && strings.TrimSpace(os.Getenv(name)) != "" {
			return i > 0 && !strings.HasPrefix(name, envPrefixCompatible)
		}
	}
	return false
}
