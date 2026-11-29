// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Package envcompat resolves renamed environment variables with a deprecation
// fallback: the ZROUTERX_ name wins, the pre-fork spellings (9ROUTERX_* and
// NINEROUTER_*) still answer when the current name is unset, with a warning so
// an operator knows to migrate. The fallback exists so an upgrade never breaks
// a running deployment's .env or systemd unit; the warning exists so the break
// is announced, not silent. This fork keeps the fallback indefinitely: 9RouterX
// deployments migrating to ZRouterX must not lose their configuration.
package envcompat

import (
	"os"
	"strconv"
	"strings"
	"sync"
)

// envPrefixCurrent and envPrefixLegacy are the two canonical spellings of the
// product's environment-variable namespace. Any name written as
// envPrefixCurrent+"X" automatically gains envPrefixLegacy+"X" as a fallback.
const (
	envPrefixCurrent = "ZROUTERX_"
	envPrefixLegacy  = "9ROUTERX_"
)

// logged dedupes the deprecation warning so a hot path polling the same
// variable warns once per process, not once per request.
var (
	loggedMu sync.Mutex
	logged   = map[string]bool{}
)

// expand inserts, immediately after every name written in the current
// ZROUTERX_ spelling, the pre-fork 9ROUTERX_ spelling of the same variable, so
// callers only name the current spelling while older deployments keep working.
// Explicit extra names (e.g. the original NINEROUTER_ spelling) keep their
// caller-supplied position and are consulted after the derived fallback.
func expand(names []string) []string {
	out := make([]string, 0, len(names)*2)
	for _, name := range names {
		out = append(out, name)
		if suffix, ok := strings.CutPrefix(name, envPrefixCurrent); ok {
			out = append(out, envPrefixLegacy+suffix)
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
		if i > 0 {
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
	current := currentName(names, expanded)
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

func currentName(names, expanded []string) string {
	for _, name := range names {
		if strings.HasPrefix(name, envPrefixCurrent) {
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
	if strings.TrimSpace(os.Getenv(expanded[0])) != "" {
		return false
	}
	for _, name := range expanded[1:] {
		if name != "" && strings.TrimSpace(os.Getenv(name)) != "" {
			return true
		}
	}
	return false
}
