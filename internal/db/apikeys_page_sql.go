package db

import (
	"database/sql/driver"
	"fmt"
	"strings"

	"modernc.org/sqlite"

	"zrouterx/proxy/internal/handlerutil"
)

// SQLite's built-in lower/trim only understand ASCII. Keep paging searches and
// ledger spellings identical to the Go readers, including Unicode key names,
// whitespace, hash-only sentinels and legacy keys without a stored display.
// Registration runs before any database connections open. Retain an error for
// the caller rather than panicking during package initialization.
var apiKeyPageFunctionsErr = registerAPIKeyPageFunctions()

func registerAPIKeyPageFunctions() error {
	functions := []struct {
		name string
		args int32
		call func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error)
	}{
		{"zeroroute_key_lower", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			return strings.ToLower(apiKeySQLText(args[0])), nil
		}},
		{"zeroroute_key_mask", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			return handlerutil.MaskAPIKey(apiKeySQLText(args[0])), nil
		}},
		{"zeroroute_key_identity", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			key := apiKeySQLText(args[0])
			if key != "" && !strings.HasPrefix(key, hashedKeyPrefix) {
				return key, nil
			}
			return apiKeySQLText(args[1]), nil
		}},
		{"zeroroute_key_display", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			if display := apiKeySQLText(args[1]); display != "" {
				return display, nil
			}
			key := apiKeySQLText(args[0])
			n := handlerutil.RuneCount(key)
			if n <= 12 {
				return "***", nil
			}
			return handlerutil.RunePrefix(key, 6) + strings.Repeat("•", n-10) + handlerutil.RuneSuffix(key, 4), nil
		}},
	}
	for _, function := range functions {
		// Callbacks never retain arguments or re-enter SQLite. Besides avoiding
		// copies, this preserves embedded NULs in hash-only key sentinels.
		if err := sqlite.RegisterFunction(function.name, &sqlite.FunctionImpl{
			NArgs: function.args, Deterministic: true, VolatileArgs: true, Scalar: function.call,
		}); err != nil {
			return fmt.Errorf("register api key paging function %s: %w", function.name, err)
		}
	}
	return nil
}

func apiKeySQLText(value driver.Value) string {
	text, _ := value.(string)
	return text
}
